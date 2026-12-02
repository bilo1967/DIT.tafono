package config

import (
	"encoding/json"
	"errors"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"unicode/utf8"
)

// HotWords is the editor payload; the list and its global bias are stored separately.
type HotWords struct {
	Text  string  `json:"text"`
	Boost float64 `json:"boost"`
}

var hotWordsMu sync.Mutex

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
	hotWordsMu.Lock()
	defer hotWordsMu.Unlock()
	value := HotWords{Boost: 1.5}
	var legacy struct {
		Text  *string `json:"text"`
		Boost float64 `json:"boost"`
	}
	legacy.Boost = value.Boost
	data, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return value, err
	}
	if err == nil {
		if err := json.Unmarshal([]byte(strings.TrimPrefix(string(data), "\ufeff")), &legacy); err != nil {
			return value, err
		}
		value.Boost = legacy.Boost
	}
	list, err := os.ReadFile(filepath.Join(filepath.Dir(path), "hotwords-list.txt"))
	if err == nil {
		value.Text = normalizeHotWordsText(string(list))
		return value, value.Validate()
	}
	if !errors.Is(err, os.ErrNotExist) {
		return value, err
	}
	if legacy.Text != nil {
		value.Text = migrateHotWordsText(*legacy.Text)
		if err := value.Validate(); err != nil {
			return value, err
		}
		// Install the list before removing its legacy JSON copy. A failed save
		// restores the previous list and leaves the original settings intact.
		return value, saveHotWordsFiles(path, value)
	}
	return value, value.Validate()
}

func (*ConfigService) SaveHotWords(value HotWords) error {
	path, err := Path("hotwords.json")
	if err != nil {
		return err
	}
	return saveHotWords(path, value)
}

func saveHotWords(path string, value HotWords) error {
	hotWordsMu.Lock()
	defer hotWordsMu.Unlock()
	if err := value.Validate(); err != nil {
		return err
	}
	return saveHotWordsFiles(path, value)
}

// saveHotWordsFiles is called with hotWordsMu held, so readers see a consistent pair.
func saveHotWordsFiles(path string, value HotWords) error {
	settings, err := json.MarshalIndent(struct {
		Boost float64 `json:"boost"`
	}{value.Boost}, "", "  ")
	if err != nil {
		return err
	}
	listPath := filepath.Join(filepath.Dir(path), "hotwords-list.txt")
	previous, readErr := os.ReadFile(listPath)
	if readErr != nil && !errors.Is(readErr, os.ErrNotExist) {
		return readErr
	}
	text := normalizeHotWordsText(value.Text)
	if text != "" {
		text += "\n"
	}
	if err := writePortableFile(listPath, []byte(text)); err != nil {
		return err
	}
	if err := writePortableFile(path, append(settings, '\n')); err != nil {
		var restoreErr error
		if readErr == nil {
			restoreErr = writePortableFile(listPath, previous)
		} else {
			restoreErr = os.Remove(listPath)
		}
		return errors.Join(err, restoreErr)
	}
	return nil
}

func normalizeHotWordsText(text string) string {
	text = strings.TrimPrefix(text, "\ufeff")
	text = strings.ReplaceAll(text, "\r\n", "\n")
	return strings.TrimSpace(strings.ReplaceAll(text, "\r", "\n"))
}

// Remove only the valid per-entry suffix used by the former JSON editor.
func migrateHotWordsText(text string) string {
	lines := strings.Split(normalizeHotWordsText(text), "\n")
	for i, line := range lines {
		parts := strings.Fields(line)
		if len(parts) < 2 {
			continue
		}
		suffix := parts[len(parts)-1]
		if score, ok := strings.CutPrefix(suffix, ":"); ok {
			boost, err := strconv.ParseFloat(score, 32)
			if err == nil && validBoost(boost) {
				lines[i] = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(line), suffix))
			}
		}
	}
	return strings.Join(lines, "\n")
}

func (value HotWords) Validate() error {
	if !validBoost(value.Boost) {
		return errors.New("Hot words bias must be a positive number representable by the recognizer.")
	}
	if !utf8.ValidString(value.Text) || strings.ContainsRune(value.Text, '\x00') {
		return errors.New("Hot words must be a UTF-8 list of words or phrases.")
	}
	return nil
}

func validBoost(value float64) bool {
	return float32(value) > 0 && value <= math.MaxFloat32
}
