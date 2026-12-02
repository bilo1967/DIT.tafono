package kroko

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/bilo1967/DIT.tafono/internal/config"
	"golang.org/x/text/unicode/norm"
)

type HotWordStatus struct {
	Line      int      `json:"line"`
	Phrase    string   `json:"phrase"`
	Score     float64  `json:"score"`
	Sequences []string `json:"sequences,omitempty"`
	Error     string   `json:"error,omitempty"`
}

type HotWordsStatus struct {
	Model             string          `json:"model"`
	VocabularySize    int             `json:"vocabularySize"`
	VocabularyWarning string          `json:"vocabularyWarning,omitempty"`
	Mode              string          `json:"mode"`
	Entries           []HotWordStatus `json:"entries,omitempty"`
	Loaded            int             `json:"loaded"`
	Error             string          `json:"error,omitempty"`
}

const hotWordAlternatives = 3

type tokenPath struct {
	length int
	rank   uint64
	text   string
}

// Package tables contain IDs, not the tokenizer's original merge rules.
// Keep a few viable paths, favoring fewer pieces and using IDs to break ties.
func segmentHotWord(phrase string, tokens map[string]int, wordBoundary bool) []tokenPath {
	separator := ""
	if wordBoundary {
		separator = "▁"
	}
	words := strings.Fields(norm.NFC.String(phrase))
	text := strings.Join(words, separator)
	if wordBoundary {
		text = separator + text
	}
	paths := make([][]tokenPath, len(text)+1)
	paths[len(text)] = []tokenPath{{}}
	for offset := len(text) - 1; offset >= 0; offset-- {
		if text[offset]&0xc0 == 0x80 {
			continue
		}
		for symbol, id := range tokens {
			// Kroko reserves a token starting with ':' for a per-entry score.
			if symbol == "" || strings.HasPrefix(symbol, "<") || strings.HasPrefix(symbol, ":") || !strings.HasPrefix(text[offset:], symbol) {
				continue
			}
			for _, suffix := range paths[offset+len(symbol)] {
				sequence := symbol
				if suffix.text != "" {
					sequence += " " + suffix.text
				}
				paths[offset] = append(paths[offset], tokenPath{suffix.length + 1, suffix.rank + uint64(id), sequence})
			}
		}
		slices.SortFunc(paths[offset], func(a, b tokenPath) int {
			if a.length != b.length {
				return a.length - b.length
			}
			if a.rank != b.rank {
				if a.rank < b.rank {
					return -1
				}
				return 1
			}
			return strings.Compare(a.text, b.text)
		})
		paths[offset] = paths[offset][:min(len(paths[offset]), hotWordAlternatives)]
	}
	return paths[0]
}

func compileHotWords(words config.HotWords, tokens map[string]int) ([]HotWordStatus, string, int) {
	var rows []HotWordStatus
	var file strings.Builder
	var count int
	wordBoundary := false
	for symbol := range tokens {
		if strings.HasPrefix(symbol, "▁") {
			wordBoundary = true
			break
		}
	}
	for index, line := range strings.Split(words.Text, "\n") {
		parts := strings.Fields(line)
		if len(parts) == 0 {
			continue
		}
		row := HotWordStatus{Line: index + 1, Score: words.Boost}
		row.Phrase = strings.Join(parts, " ")
		for _, option := range segmentHotWord(row.Phrase, tokens, wordBoundary) {
			row.Sequences = append(row.Sequences, option.text)
			file.WriteString(option.text + "\n")
			count++
		}
		if len(row.Sequences) == 0 {
			row.Error = "The active model cannot represent this spelling."
		}
		rows = append(rows, row)
	}
	return rows, file.String(), count
}

func confirmHotWords(path string, expected int, status *HotWordsStatus) {
	var report struct {
		Encoded bool `json:"encoded"`
		Loaded  int  `json:"loaded"`
	}
	raw, err := os.ReadFile(path)
	if err != nil || json.Unmarshal(raw, &report) != nil {
		status.Mode = "unconfirmed"
		status.Error = "Kroko did not confirm loading the generated hot words."
		return
	}
	if !report.Encoded || report.Loaded != expected {
		status.Mode = "error"
		status.Error = "Kroko rejected the generated hot words."
		return
	}
	status.Mode = "loaded"
	status.Loaded = report.Loaded
}

func prepareHotWords(base, tempDir string, extra []string, tokens map[string]int, canReport bool, status *HotWordsStatus) ([]string, string, int, func()) {
	cleanup := func() {}
	for _, option := range extra {
		if strings.HasPrefix(option, "--hotwords-file=") || strings.HasPrefix(option, "--config=") {
			status.Mode = "manual"
			return extra, "", 0, cleanup
		}
	}
	words, err := config.LoadPortableHotWords(base)
	if err != nil {
		status.Mode, status.Error = "error", err.Error()
		return extra, "", 0, cleanup
	}
	if strings.TrimSpace(words.Text) == "" {
		return extra, "", 0, cleanup
	}
	if len(tokens) == 0 {
		status.Mode, status.Error = "error", "The active model vocabulary is unavailable."
		return extra, "", 0, cleanup
	}
	entries, data, count := compileHotWords(words, tokens)
	status.Entries = entries
	if count == 0 {
		status.Mode, status.Error = "error", "None of the hot words could be converted."
		return extra, "", 0, cleanup
	}
	generatedDir, err := os.MkdirTemp(tempDir, ".kroko-hotwords-*")
	if err != nil {
		status.Mode, status.Error = "error", err.Error()
		return extra, "", 0, cleanup
	}
	cleanup = func() { _ = os.RemoveAll(generatedDir) }
	wordsPath := filepath.Join(generatedDir, "hotwords.txt")
	if err := os.WriteFile(wordsPath, []byte(data), 0600); err != nil {
		cleanup()
		status.Mode, status.Error = "error", err.Error()
		return extra, "", 0, func() {}
	}
	extra = slices.DeleteFunc(extra, func(option string) bool {
		name, _, _ := strings.Cut(option, "=")
		return name == "--decoding-method" || name == "--modeling-unit" || name == "--bpe-vocab" || name == "--hotwords-score"
	})
	extra = append(extra, "--decoding-method=modified_beam_search", "--hotwords-file="+wordsPath,
		"--hotwords-score="+strconv.FormatFloat(words.Boost, 'g', -1, 32))
	if !canReport {
		status.Mode, status.Error = "unconfirmed", "The installed Kroko runtime does not report how many hot words it loaded."
		return extra, "", count, cleanup
	}
	reportPath := filepath.Join(generatedDir, "report.json")
	extra = append(extra, "--modeling-unit=tokens", "--hotwords-report-file="+reportPath)
	return extra, reportPath, count, cleanup
}
