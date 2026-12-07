package kroko

import (
	"github.com/bilo1967/DIT.tafono/internal/config"
	shared "github.com/bilo1967/dit-asrlib/kroko"
)

// KrokoConfig uses the shared decoder settings; persistence belongs to the app.
type KrokoConfig = shared.Config

const defaultKrokoModel = "Kroko-IT-Community-64-L-Streaming-001.data"

func defaultKrokoConfig() KrokoConfig {
	cfg := shared.DefaultConfig()
	cfg.Model = defaultKrokoModel
	return cfg
}

func loadKrokoConfig() (KrokoConfig, error) {
	cfg := defaultKrokoConfig()
	if err := config.ReadJSON("kroko.json", &cfg); err != nil {
		return cfg, err
	}
	if err := cfg.Validate(); err != nil {
		return cfg, err
	}
	model, err := shared.ModelForID(cfg.Model)
	if err != nil {
		return cfg, err
	}
	cfg.Model = model.ID
	return cfg, nil
}

// EnsureConfig initializes the portable model settings on first run.
func EnsureConfig() error {
	return config.EnsureFile("kroko.json", defaultKrokoConfig())
}

func saveKrokoConfig(cfg KrokoConfig) error {
	if err := cfg.Validate(); err != nil {
		return err
	}
	return config.SaveJSON("kroko.json", cfg)
}
