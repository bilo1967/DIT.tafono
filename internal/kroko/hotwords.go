package kroko

import (
	"encoding/json"
	"fmt"
	"os"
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
			if strings.HasPrefix(symbol, "<") || !strings.HasPrefix(text[offset:], symbol) {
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
		if score, ok := strings.CutPrefix(parts[len(parts)-1], ":"); ok {
			row.Score, _ = strconv.ParseFloat(score, 32)
			parts = parts[:len(parts)-1]
		}
		row.Phrase = strings.Join(parts, " ")
		for _, option := range segmentHotWord(row.Phrase, tokens, wordBoundary) {
			row.Sequences = append(row.Sequences, option.text)
			fmt.Fprintf(&file, "%s :%s\n", option.text, strconv.FormatFloat(row.Score, 'f', -1, 32))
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
	wordsPath, err := writeHotWordsFile(tempDir, ".kroko-hotwords-*", data)
	if err != nil {
		status.Mode, status.Error = "error", err.Error()
		return extra, "", 0, cleanup
	}
	extra = slices.DeleteFunc(extra, func(option string) bool {
		name, _, _ := strings.Cut(option, "=")
		return name == "--decoding-method" || name == "--modeling-unit" || name == "--bpe-vocab"
	})
	extra = append(extra, "--decoding-method=modified_beam_search", "--hotwords-file="+wordsPath)
	cleanup = func() { os.Remove(wordsPath) }
	if !canReport {
		status.Mode, status.Error = "unconfirmed", "The installed Kroko runtime does not report how many hot words it loaded."
		return extra, "", count, cleanup
	}
	reportPath, err := writeHotWordsFile(tempDir, ".kroko-hotwords-report-*", "")
	if err != nil {
		status.Mode, status.Error = "unconfirmed", err.Error()
		return extra, "", count, cleanup
	}
	cleanup = func() { os.Remove(wordsPath); os.Remove(reportPath) }
	extra = append(extra, "--modeling-unit=tokens", "--hotwords-report-file="+reportPath)
	return extra, reportPath, count, cleanup
}

func writeHotWordsFile(dir, pattern, data string) (string, error) {
	file, err := os.CreateTemp(dir, pattern)
	if err != nil {
		return "", err
	}
	_, writeErr := file.WriteString(data)
	closeErr := file.Close()
	if writeErr != nil || closeErr != nil {
		os.Remove(file.Name())
		if writeErr != nil {
			return "", writeErr
		}
		return "", closeErr
	}
	return file.Name(), nil
}
