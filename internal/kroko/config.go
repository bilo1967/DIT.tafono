package kroko

import (
 "errors"
 "math"

 "github.com/bilo1967/DIT.tafono/internal/config"
)

// KrokoConfig exposes endpoint timing for experiments without recompilation.
type KrokoConfig struct {
 Model string `json:"model"`
 Rule1MinTrailingSilence float32 `json:"rule1MinTrailingSilence"`
 Rule2MinTrailingSilence float32 `json:"rule2MinTrailingSilence"`
 Rule3MinUtteranceLength float32 `json:"rule3MinUtteranceLength"`
}

func defaultKrokoConfig() KrokoConfig {
 return KrokoConfig{
  Model: defaultKrokoModel,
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
 _,err:=krokoModelForID(cfg.Model)
 return err
}

func loadKrokoConfig() (KrokoConfig, error) {
 cfg := defaultKrokoConfig()
 if err := config.ReadJSON("kroko.json", &cfg); err != nil { return cfg, err }
 if err:=cfg.validate();err!=nil{return cfg,err}
 model,_:=krokoModelForID(cfg.Model)
 cfg.Model=model.ID
 return cfg,nil
}

// EnsureConfig initializes the portable model settings on first run.
func EnsureConfig() error {
 return config.EnsureFile("kroko.json", defaultKrokoConfig())
}

func saveKrokoConfig(cfg KrokoConfig) error {
 if err:=cfg.validate();err!=nil{return err}
 return config.SaveJSON("kroko.json",cfg)
}
