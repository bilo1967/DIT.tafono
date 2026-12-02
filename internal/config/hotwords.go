package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

type HotWords struct {
	Text  string  `json:"text"`
	Boost float64 `json:"boost"`
}

func (*ConfigService) LoadHotWords() (HotWords, error) {
	path, err := Path("hotwords.json")
	if err != nil {
		return HotWords{}, err
	}
	return loadHotWords(path)
}

func LoadPortableHotWords(base string) (HotWords, error) {
	return loadHotWords(filepath.Join(base, "config", "hotwords.json"))
}

func loadHotWords(path string) (HotWords, error) {
	value := HotWords{Boost: 1.5}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return value, nil
	}
	if err != nil {
		return value, err
	}
	if err := json.Unmarshal(data, &value); err != nil {
		return value, err
	}
	return value, value.Validate()
}

func (*ConfigService) SaveHotWords(value HotWords) error {
	if err := value.Validate(); err != nil {
		return err
	}
	value.Text = strings.TrimSpace(value.Text)
	return SaveJSON("hotwords.json", value)
}

func (value HotWords) Validate() error {
	if !validBoost(value.Boost) {
		return errors.New("Default boost must be a positive number.")
	}
	for i, line := range strings.Split(value.Text, "\n") {
		words := strings.Fields(line)
		for j, word := range words {
			if !strings.HasPrefix(word, ":") {
				continue
			}
			score, err := strconv.ParseFloat(word[1:], 32)
			if j == 0 || j != len(words)-1 || err != nil || !validBoost(score) {
				return fmt.Errorf("Hot words line %d: use a phrase followed by an optional boost, e.g. phrase :2.0.", i+1)
			}
			break
		}
	}
	return nil
}

func validBoost(value float64) bool {
	return value > 0 && value <= math.MaxFloat32
}
