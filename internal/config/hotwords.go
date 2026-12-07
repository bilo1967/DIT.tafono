package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/bilo1967/dit-asrlib/kroko"
)

// HotWords uses the shared decoder configuration directly.
type HotWords = kroko.HotWords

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

func (*ConfigService) SaveHotWords(words HotWords) error {
	path, err := Path("hotwords.json")
	if err != nil {
		return err
	}
	return saveHotWords(path, words)
}

func btoi(value bool) int {
	if value {
		return 1
	}
	return 0
}

// normalizeHotWordsText accepts ordinary UTF-8 lists edited on Windows or Unix.
func normalizeHotWordsText(text string) string {
	text = strings.TrimPrefix(text, "\ufeff")
	text = strings.ReplaceAll(text, "\r\n", "\n")
	return strings.TrimSpace(strings.ReplaceAll(text, "\r", "\n"))
}

// normalizeHotWords associates optional scores with canonical, case-sensitive
// phrases and removes scores for entries no longer present in the editable list.
func normalizeHotWords(words kroko.HotWords) (kroko.HotWords, error) {
	words.Text = normalizeHotWordsText(words.Text)
	words.Tokenization = words.EffectiveTokenization()
	biases := make(map[string]float64, len(words.Biases))
	for phrase, score := range words.Biases {
		if !utf8.ValidString(phrase) || strings.ContainsRune(phrase, '\x00') {
			return words, errors.New("Phrases with an individual bias must be valid UTF-8.")
		}
		phrase = kroko.NormalizeHotWordPhrase(phrase)
		if previous, exists := biases[phrase]; exists && previous != score {
			return words, fmt.Errorf("The phrase %q has conflicting biases.", phrase)
		}
		biases[phrase] = score
	}
	words.Biases = biases
	if err := words.Validate(); err != nil {
		return words, err
	}
	words.Biases = nil
	for _, line := range strings.Split(words.Text, "\n") {
		phrase := kroko.NormalizeHotWordPhrase(line)
		if score, exists := biases[phrase]; exists {
			if words.Biases == nil {
				words.Biases = make(map[string]float64)
			}
			words.Biases[phrase] = score
		}
	}
	return words, nil
}

// hotWordsEntry stores a phrase and its optional override together.
// A pointer distinguishes an inherited bias from an explicit zero.
type hotWordsEntry struct {
	Text string   `json:"text"`
	Bias *float64 `json:"bias,omitempty"`
}

// hotWordsFile is the single on-disk configuration. The frontend and decoder
// retain their existing in-memory representation.
type hotWordsFile struct {
	Boost        float64         `json:"boost"`
	Tokenization string          `json:"tokenization"`
	Entries      []hotWordsEntry `json:"entries"`
}

// loadHotWords reads the complete configuration as one snapshot under the lock.
func loadHotWords(path string) (kroko.HotWords, error) {
	hotWordsMu.Lock()
	defer hotWordsMu.Unlock()
	words := kroko.DefaultHotWords()
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return words, nil
	}
	if err != nil {
		return words, err
	}
	settings := hotWordsFile{Boost: words.Boost, Tokenization: words.Tokenization}
	raw := strings.TrimPrefix(string(data), "\ufeff")
	if !utf8.ValidString(raw) {
		return words, errors.New("hotwords.json must contain valid UTF-8.")
	}
	// The old editor stored a boost and optionally text, but no entries array.
	// Start with an empty list rather than migrating that obsolete format.
	var fields map[string]json.RawMessage
	if err := json.Unmarshal([]byte(raw), &fields); err == nil && fields != nil {
		if _, hasEntries := fields["entries"]; !hasEntries {
			_, hasBoost := fields["boost"]
			_, hasText := fields["text"]
			if (hasBoost || hasText) && len(fields) == btoi(hasBoost)+btoi(hasText) {
				return words, nil
			}
		}
	}
	decoder := json.NewDecoder(strings.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&settings); err != nil {
		return words, fmt.Errorf("hotwords.json: %w", err)
	}
	if !json.Valid([]byte(raw)) || settings.Entries == nil {
		return words, errors.New("hotwords.json must contain a valid entries array.")
	}
	words.Boost = settings.Boost
	words.Tokenization = settings.Tokenization
	lines := make([]string, 0, len(settings.Entries))
	seen := make(map[string]*float64)
	for _, entry := range settings.Entries {
		phrase := kroko.NormalizeHotWordPhrase(entry.Text)
		if phrase == "" || strings.ContainsAny(entry.Text, "\r\n\x00") {
			return words, errors.New("Each hot word must contain one non-empty phrase.")
		}
		if previous, exists := seen[phrase]; exists {
			if (previous == nil) != (entry.Bias == nil) || (previous != nil && entry.Bias != nil && *previous != *entry.Bias) {
				return words, fmt.Errorf("The phrase %q has conflicting biases.", phrase)
			}
		}
		seen[phrase] = entry.Bias
		lines = append(lines, entry.Text)
		if entry.Bias != nil {
			if words.Biases == nil {
				words.Biases = make(map[string]float64)
			}
			words.Biases[phrase] = *entry.Bias
		}
	}
	words.Text = strings.Join(lines, "\n")
	return normalizeHotWords(words)
}

// saveHotWords writes the same single JSON file as LS.DIT.
func saveHotWords(path string, words HotWords) error {
	words, err := normalizeHotWords(words)
	if err != nil {
		return err
	}
	hotWordsMu.Lock()
	defer hotWordsMu.Unlock()
	settings := hotWordsFile{
		Boost:        words.Boost,
		Tokenization: words.Tokenization,
		Entries:      make([]hotWordsEntry, 0),
	}
	for _, line := range strings.Split(words.Text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		entry := hotWordsEntry{Text: line}
		if bias, exists := words.Biases[kroko.NormalizeHotWordPhrase(line)]; exists {
			entry.Bias = &bias
		}
		settings.Entries = append(settings.Entries, entry)
	}
	data, err := json.MarshalIndent(settings, "", "  ")
	if err != nil {
		return err
	}
	return writePortableFile(path, append(data, '\n'))
}
