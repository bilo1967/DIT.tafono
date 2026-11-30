package main

import (
 "encoding/binary"
 "errors"
 "math"
 "fmt"
 "os"
 "path/filepath"
 "sync"
 "strings"
 "time"

 sherpa "github.com/k2-fsa/sherpa-onnx-go/sherpa_onnx"
 "github.com/wailsapp/wails/v3/pkg/application"
)

const krokoSampleRate = 16000

// KrokoConfig exposes endpoint timing for experiments without recompilation.
type KrokoConfig struct {
 Model string `json:"model"`
 Rule1MinTrailingSilence float32 `json:"rule1MinTrailingSilence"`
 Rule2MinTrailingSilence float32 `json:"rule2MinTrailingSilence"`
 Rule3MinUtteranceLength float32 `json:"rule3MinUtteranceLength"`
}

func defaultKrokoConfig() KrokoConfig {
 return KrokoConfig{
  Model: "64",
  Rule1MinTrailingSilence: 0.25,
  Rule2MinTrailingSilence: 0.125,
  Rule3MinUtteranceLength: 10,
 }
}

func (cfg KrokoConfig) validate() error {
 values := []float32{cfg.Rule1MinTrailingSilence,cfg.Rule2MinTrailingSilence,cfg.Rule3MinUtteranceLength}
 for _, v := range values {
  if v <= 0 || v > 120 || math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
   return errors.New("kroko.json: endpoint timing must be within (0, 120] seconds")
  }
 }
 if cfg.Model!="pro32" {if _,err:=krokoModelForID(cfg.Model);err!=nil{return err}}
 return nil
}

func loadKrokoConfig() (KrokoConfig, error) {
 cfg := defaultKrokoConfig()
 if err := readJSON("kroko.json", &cfg); err != nil { return cfg, err }
 return cfg, cfg.validate()
}

// LoadKroko exposes model selection and timing from kroko.json to Setup.
func (*ConfigService) LoadKroko() (KrokoConfig,error) { return loadKrokoConfig() }

// SaveKroko validates the selected model and all three endpoint settings.
func (*ConfigService) SaveKroko(cfg KrokoConfig) error {
 if err:=cfg.validate();err!=nil{return err}
 return saveJSON("kroko.json",cfg)
}

// One recognizer per audio session. Decoder runs on its stream handler goroutine,
// never on the WebView audio worklet thread.
func registerKrokoStream(app *application.App) {
 var exclusive sync.Mutex
 app.HandleStream("kroko-audio", func(conn *application.StreamConn) {
  exclusive.Lock()
  defer exclusive.Unlock()
  defer conn.Close()

  executable, err := os.Executable()
  if err != nil { _ = conn.SendJSON(map[string]string{"type":"error","message":err.Error()}); return }
  settings,err:=loadKrokoConfig()
  if err!=nil { _=conn.SendJSON(map[string]string{"type":"error","message":fmt.Sprintf("Kroko configuration: %v",err)}); return }
  if settings.Model=="pro32" {
   err:=runKrokoPro(conn,filepath.Dir(executable),func(phase string,bytes int64){
    _=conn.SendJSON(map[string]any{"type":"download","phase":phase,"model":"Pro 32","bytes":bytes})
   })
   if err!=nil{_=conn.SendJSON(map[string]string{"type":"error","message":fmt.Sprintf("Kroko Pro: %v",err)})}
   return
  }
  model,err:=krokoModelForID(settings.Model)
  if err!=nil{_=conn.SendJSON(map[string]string{"type":"error","message":err.Error()});return}
  modelDir,err:=krokoDownloadAndPrepare(filepath.Dir(executable),model,func(phase string, bytes int64){
   _=conn.SendJSON(map[string]any{"type":"download","phase":phase,"model":model.ID,"bytes":bytes})
  })
  if err!=nil {
   _=conn.SendJSON(map[string]string{"type":"error","message":fmt.Sprintf("Kroko model %s: %v",model.ID,err)})
   return
  }

  endpoint := settings
  cfg := sherpa.OnlineRecognizerConfig{}
  cfg.FeatConfig = sherpa.FeatureConfig{SampleRate:krokoSampleRate,FeatureDim:80}
  cfg.ModelConfig.Transducer.Encoder = filepath.Join(modelDir,"encoder.onnx")
  cfg.ModelConfig.Transducer.Decoder = filepath.Join(modelDir,"decoder.onnx")
  cfg.ModelConfig.Transducer.Joiner = filepath.Join(modelDir,"joiner.onnx")
  cfg.ModelConfig.Tokens = filepath.Join(modelDir,"tokens.txt")
  cfg.ModelConfig.NumThreads = 2
  cfg.ModelConfig.Provider = "cpu"
  cfg.DecodingMethod = "greedy_search"
  cfg.EnableEndpoint = 1
  cfg.Rule1MinTrailingSilence = endpoint.Rule1MinTrailingSilence
  cfg.Rule2MinTrailingSilence = endpoint.Rule2MinTrailingSilence
  cfg.Rule3MinUtteranceLength = endpoint.Rule3MinUtteranceLength

  loadStarted := time.Now()
  recognizer := sherpa.NewOnlineRecognizer(&cfg)
  if recognizer == nil { _ = conn.SendJSON(map[string]string{"type":"error","message":"Could not initialize Kroko"}); return }
  defer sherpa.DeleteOnlineRecognizer(recognizer)
  stream := sherpa.NewOnlineStream(recognizer)
  if stream == nil { _ = conn.SendJSON(map[string]string{"type":"error","message":"Could not create the Kroko stream"}); return }
  defer sherpa.DeleteOnlineStream(stream)
  loadMs := time.Since(loadStarted).Milliseconds()
  _ = conn.SendJSON(map[string]any{"type":"ready","loadMs":loadMs,"model":model.ID})
  last := ""
  for {
   frame, err := conn.Receive()
   if err != nil { return }
   finished := isKrokoEnd(frame)
   if finished {
    stream.InputFinished()
   } else {
    if len(frame)==0 || len(frame)%2!=0 {continue}
    samples := make([]float32, len(frame)/2)
    for i := range samples { samples[i] = float32(int16(binary.LittleEndian.Uint16(frame[i*2:]))) / 32768 }
    stream.AcceptWaveform(krokoSampleRate, samples)
   }
   for recognizer.IsReady(stream) { recognizer.Decode(stream) }
   result := recognizer.GetResult(stream)
   if result != nil {
    raw := result.Text
    if finished || recognizer.IsEndpoint(stream) {
     if raw != "" {
      _ = conn.SendJSON(map[string]any{"type":"final","text":raw,"tokenText":strings.Join(result.Tokens, "")})
     }
     if !finished { recognizer.Reset(stream) }
     last = ""
    } else if raw != last {
     last = raw
     _ = conn.SendJSON(map[string]any{"type":"interim","text":raw})
    }
   }
   if finished {
    _ = conn.SendJSON(map[string]string{"type":"done"})
    return
   }
  }
 })
}

// PCM16 frames are even in length. The one-byte control frame drains the recognizer.
func isKrokoEnd(frame []byte) bool {
 return len(frame)==1 && frame[0]==1
}
