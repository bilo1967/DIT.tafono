package main

import (
 "errors"
 "math"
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
 if err := readJSON("kroko.json", &cfg); err != nil { return cfg, err }
 if err:=cfg.validate();err!=nil{return cfg,err}
 model,_:=krokoModelForID(cfg.Model)
 cfg.Model=model.ID
 return cfg,nil
}

// LoadKroko exposes model selection and timing from kroko.json to Setup.
func (*ConfigService) LoadKroko() (KrokoConfig,error) { return loadKrokoConfig() }

// SaveKroko validates the selected model and all three endpoint settings.
func (*ConfigService) SaveKroko(cfg KrokoConfig) error {
 if err:=cfg.validate();err!=nil{return err}
 return saveJSON("kroko.json",cfg)
}
