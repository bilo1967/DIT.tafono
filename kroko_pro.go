package main

import (
 "encoding/binary"
 "encoding/json"
 "errors"
 "fmt"
 "math"
 "io"
 "net"
 "net/http"
 "os"
 "os/exec"
 "path/filepath"
 "strings"
 "strconv"
 "sync"
 "time"

 "github.com/gorilla/websocket"
 "github.com/wailsapp/wails/v3/pkg/application"
)

const krokoProFile = "Kroko-IT-Pro-32-L-Streaming-001.data"
const krokoProSize int64 = 155850622

func krokoProModel(base string, progress func(string,int64)) (string,error) {
 folder:=filepath.Join(base,"models","kroko-it","pro-32")
 if err:=os.MkdirAll(folder,0700);err!=nil{return "",err}
 path:=filepath.Join(folder,krokoProFile)
 if s,e:=os.Stat(path);e==nil && s.Size()==krokoProSize {if progress!=nil{progress("cached",s.Size())};return path,nil}
 if progress!=nil{progress("start",0)}
 cli:=http.Client{Timeout:20*time.Minute}
 resp,err:=cli.Get("https://download.kroko.ai/models/"+krokoProFile)
 if err!=nil{return "",err}
 defer resp.Body.Close()
 if resp.StatusCode!=200{return "",fmt.Errorf("download Kroko Pro: HTTP %d",resp.StatusCode)}
 if resp.ContentLength>0 && resp.ContentLength!=krokoProSize{return "",fmt.Errorf("unexpected size: %d",resp.ContentLength)}
 temp,err:=os.CreateTemp(folder,".pro-*.data")
 if err!=nil{return "",err}
 defer os.Remove(temp.Name())
 buf:=make([]byte,128*1024)
 var total int64
 last:=time.Now()
 for {
  n,e:=resp.Body.Read(buf)
  if n>0{
   total+=int64(n)
   if total>krokoProSize{temp.Close();return "",errors.New("Pro model exceeds the size limit")}
   if _,err:=temp.Write(buf[:n]);err!=nil{temp.Close();return "",err}
   if progress!=nil && time.Since(last)>time.Second{progress("progress",total);last=time.Now()}
  }
  if e==io.EOF{break}
  if e!=nil{temp.Close();return "",e}
 }
 if err:=temp.Close();err!=nil{return "",err}
 if total!=krokoProSize{return "",fmt.Errorf("incomplete download: %d bytes",total)}
 _=os.Remove(path)
 if err:=os.Rename(temp.Name(),path);err!=nil{return "",err}
 if progress!=nil{progress("complete",total)}
 return path,nil
}

// Local key is kept outside preferences.json, which is routinely shared in bug reports.
func krokoProKeyPath() (string,error) {
 p,err:=configPath("preferences.json")
 if err!=nil{return "",err}
 return filepath.Join(filepath.Dir(p),"kroko-pro.key"),nil
}
func (*ConfigService) HasProKey() (bool,error) {
 path,err:=krokoProKeyPath();if err!=nil{return false,err}
 raw,err:=os.ReadFile(path)
 if errors.Is(err,os.ErrNotExist){return false,nil}
 return len(strings.TrimSpace(string(raw)))==64,err
}
func (*ConfigService) SaveProKey(key string) error {
 key=strings.TrimSpace(key)
 if key=="" {return nil} // Blank field means keep existing key.
 if len(key)!=64{return errors.New("the Kroko Pro key must contain 64 characters")}
 for _,r:=range key{if !(r>='a'&&r<='z'||r>='A'&&r<='Z'||r>='0'&&r<='9'){return errors.New("invalid Kroko Pro key")}}
 path,err:=krokoProKeyPath();if err!=nil{return err}
 if err:=os.MkdirAll(filepath.Dir(path),0700);err!=nil{return err}
 return os.WriteFile(path,[]byte(key),0600)
}
func readKrokoProKey() (string,error) {
 path,err:=krokoProKeyPath();if err!=nil{return "",err}
 b,err:=os.ReadFile(path);if err!=nil{return "",errors.New("enter the Kroko Pro key in Settings")}
 key:=strings.TrimSpace(string(b))
 if len(key)!=64{return "",errors.New("invalid Kroko Pro key")}
 return key,nil
}

// krokoProEndpointArgs maps the same endpoint detection settings used by the
// Community recognizer to the flags supported by Kroko's local Pro server.
func krokoProEndpointArgs(cfg KrokoConfig) []string {
 number:=func(v float32) string {return strconv.FormatFloat(float64(v),'f',-1,32)}
 return []string{
  "--enable-endpoint=true",
  "--rule1-min-trailing-silence="+number(cfg.Rule1MinTrailingSilence),
  "--rule2-min-trailing-silence="+number(cfg.Rule2MinTrailingSilence),
  "--rule3-min-utterance-length="+number(cfg.Rule3MinUtteranceLength),
 }
}

// Pro runs using the official licensed local WebSocket runtime.
func runKrokoPro(conn *application.StreamConn, base string, progress func(string,int64)) error {
 started:=time.Now()
 key,err:=readKrokoProKey();if err!=nil{return err}
 endpoint,err:=loadKrokoConfig();if err!=nil{return fmt.Errorf("Kroko configuration: %w",err)}
 model,err:=krokoProModel(base,progress);if err!=nil{return err}
 binaryPath:=filepath.Join(base,"kroko-pro","kroko-onnx-online-websocket-server.exe")
 if _,err:=os.Stat(binaryPath);err!=nil{return errors.New("the Kroko Pro runtime is missing from this package")}
 if progress!=nil{progress("starting",0)}
 // Reserve a local port. The runtime bundled by SA.DIT binds exclusively
 // to 127.0.0.1, preventing LAN exposure and firewall permission prompts.
 listener,err:=net.Listen("tcp","127.0.0.1:0");if err!=nil{return err}
 port:=listener.Addr().(*net.TCPAddr).Port
 listener.Close()
 args:=[]string{"--port="+fmt.Sprint(port),"--model="+model,"--key="+key}
 args=append(args,krokoProEndpointArgs(endpoint)...)
 cmd:=exec.Command(binaryPath,args...)
 cmd.Dir=filepath.Dir(binaryPath)
 hideKrokoProConsole(cmd)
 // Do not log the subprocess command line (it contains the license key).
 if err:=cmd.Start();err!=nil{return fmt.Errorf("starting Kroko Pro: %w",err)}
 if progress!=nil{progress("initializing",0)}
 var stopOnce sync.Once
 stop:=func(){stopOnce.Do(func(){if cmd.Process!=nil{_ = cmd.Process.Kill();_,_=cmd.Process.Wait()}})}
 defer stop()
 var socket *websocket.Conn
 for i:=0;i<90;i++ {
  if i>0{time.Sleep(500*time.Millisecond)}
  if i>0 && i%20==0 && progress!=nil{progress("waiting",int64(i/2))}
  s,_,e:=websocket.DefaultDialer.Dial(fmt.Sprintf("ws://127.0.0.1:%d",port),nil)
  if e==nil{socket=s;break}
 }
 if socket==nil{return errors.New("Kroko Pro did not respond on loopback. Check the key and runtime.")}
 defer socket.Close()
 if progress!=nil{progress("connected",0)}
 _=conn.SendJSON(map[string]any{"type":"ready","model":"Pro 32","loadMs":time.Since(started).Milliseconds()})
 readDone:=make(chan struct{})
 go func(){
  defer close(readDone)
  seenFinal:=false
  for {
   _,msg,err:=socket.ReadMessage()
   if err!=nil{return}
   var result struct {
    Text string `json:"text"`
    Type string `json:"type"`
    IsFinal bool `json:"is_final"`
    Tokens []string `json:"tokens"`
   }
   if json.Unmarshal(msg,&result)!=nil || result.Text==""{continue}
   typ:="interim"
   if result.IsFinal || result.Type=="final"{typ="final"}
   packet:=map[string]any{"type":typ,"text":result.Text}
   if typ=="final" {
    text:=result.Text
    if len(result.Tokens)>0 { text=strings.Join(result.Tokens,"")
    } else if seenFinal && strings.TrimLeft(text," \t\n")==text && !strings.ContainsRune(".,;:!?…",[]rune(text)[0]) {
     text=" "+text
    }
    packet["tokenText"]=text
    seenFinal=true
   }
   _=conn.SendJSON(packet)
  }
 }()
 for {
  frame,err:=conn.Receive()
  if err!=nil{return nil}
  if isKrokoEnd(frame) {break}
  if len(frame)==0 || len(frame)%2!=0{continue}
  // Wails transports PCM16; the local Kroko server expects float32.
  out:=make([]byte,len(frame)*2)
  for i:=0;i<len(frame)/2;i++{
   sample:=float32(int16(binary.LittleEndian.Uint16(frame[i*2:]))) / 32768.0
   binary.LittleEndian.PutUint32(out[i*4:],math.Float32bits(sample))
  }
  if err:=socket.WriteMessage(websocket.BinaryMessage,out);err!=nil{return err}
 }
 if err:=socket.WriteMessage(websocket.TextMessage,[]byte("Done"));err!=nil{return err}
 select {
 case <-readDone:
 case <-time.After(5*time.Second):
  _=socket.Close()
  <-readDone
 }
 return conn.SendJSON(map[string]string{"type":"done"})
}
