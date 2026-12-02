package kroko

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/bilo1967/DIT.tafono/internal/config"
)

func TestPrepareHotWordsUsesPlainListAndOneGlobalBias(t *testing.T) {
	base := t.TempDir()
	if err := os.Mkdir(filepath.Join(base, "config"), 0700); err != nil {
		t.Fatal(err)
	}
	listPath := filepath.Join(base, "config", "hotwords-list.txt")
	list := "Gabriele Carioli\nDIT\n"
	if err := os.WriteFile(listPath, []byte(list), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(base, "config", "hotwords.json"), []byte(`{"boost":2.5}`), 0600); err != nil {
		t.Fatal(err)
	}
	tokens := map[string]int{"▁Gabriele": 1, "▁Carioli": 2, "▁DIT": 3}
	status := HotWordsStatus{Mode: "off"}
	extra := []string{"--hotwords-score=8", "--decoding-method=greedy_search", "--modeling-unit=bpe", "--bpe-vocab=old.vocab", "--num-threads=2"}
	args, report, count, cleanup := prepareHotWords(base, base, extra, tokens, true, &status)
	defer cleanup()
	if status.Error != "" || count != 2 || len(status.Entries) != 2 {
		t.Fatalf("hot words were not prepared: %+v, %d", status, count)
	}
	for _, row := range status.Entries {
		if row.Score != 2.5 {
			t.Fatalf("entry has a different bias: %+v", row)
		}
	}
	for _, want := range []string{"--hotwords-score=2.5", "--decoding-method=modified_beam_search", "--modeling-unit=tokens", "--num-threads=2"} {
		if !slices.Contains(args, want) {
			t.Fatalf("missing %s in %v", want, args)
		}
	}
	var generated string
	var scores int
	for _, arg := range args {
		if strings.HasPrefix(arg, "--hotwords-score=") {
			scores++
		}
		if strings.HasPrefix(arg, "--bpe-vocab=") {
			t.Fatalf("stale tokenizer setting remains in %v", args)
		}
		if path, ok := strings.CutPrefix(arg, "--hotwords-file="); ok {
			generated = path
		}
	}
	if scores != 1 || filepath.Base(generated) != "hotwords.txt" || filepath.Dir(generated) != filepath.Dir(report) {
		t.Fatalf("unexpected generated paths or score count: %v, %q", args, report)
	}
	data, err := os.ReadFile(generated)
	if err != nil || string(data) != "▁Gabriele ▁Carioli\n▁DIT\n" {
		t.Fatalf("runtime file must contain only token sequences: %q, %v", data, err)
	}
	if err := os.WriteFile(report, []byte(`{"encoded":true,"loaded":2}`), 0600); err != nil {
		t.Fatal(err)
	}
	confirmHotWords(report, count, &status)
	if status.Mode != "loaded" || status.Loaded != 2 {
		t.Fatalf("could not confirm loaded sequences: %+v", status)
	}
	cleanup()
	if _, err := os.Stat(filepath.Dir(generated)); !os.IsNotExist(err) {
		t.Fatalf("temporary runtime directory was not removed: %v", err)
	}
	unchanged, err := os.ReadFile(listPath)
	if err != nil || string(unchanged) != list {
		t.Fatalf("cleanup changed the user list: %q, %v", unchanged, err)
	}
}

func TestPrepareHotWordsPreservesManualConfiguration(t *testing.T) {
	for _, manual := range []string{"--hotwords-file=config/external.txt", "--config=kroko.cfg"} {
		t.Run(manual, func(t *testing.T) {
			base := t.TempDir()
			if err := os.Mkdir(filepath.Join(base, "config"), 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(base, "config", "hotwords.json"), []byte(`{"boost":"invalid"}`), 0600); err != nil {
				t.Fatal(err)
			}
			want := []string{manual, "--hotwords-score=6", "--modeling-unit=bpe", "--bpe-vocab=manual.vocab"}
			status := HotWordsStatus{Mode: "off"}
			args, report, count, cleanup := prepareHotWords(base, base, slices.Clone(want), nil, true, &status)
			cleanup()
			if !reflect.DeepEqual(args, want) || report != "" || count != 0 || status.Mode != "manual" || status.Error != "" {
				t.Fatalf("manual settings were changed: %v, %q, %d, %+v", args, report, count, status)
			}
		})
	}
}

func TestCompileHotWordsDoesNotInterpretLiteralTextAsBias(t *testing.T) {
	tokens := map[string]int{"▁A": 1, "▁": 2, ":": 3, ":4.0": 4, "4": 5, ".": 6, "0": 7}
	rows, generated, count := compileHotWords(config.HotWords{Text: "A :4.0\nA", Boost: 2.5}, tokens)
	if count != 1 || len(rows) != 2 || rows[0].Phrase != "A :4.0" || rows[0].Error == "" {
		t.Fatalf("literal per-entry syntax was interpreted as a bias: %+v, %q, %d", rows, generated, count)
	}
	if generated != "▁A\n" || rows[1].Score != 2.5 {
		t.Fatalf("invalid tokens changed another entry or its global bias: %+v, %q", rows, generated)
	}
	// A colon inside a complete symbol is safe: only a leading ':' is reserved.
	tokens["▁:"] = 8
	_, generated, count = compileHotWords(config.HotWords{Text: "A :4.0", Boost: 2.5}, tokens)
	if count != 1 || generated != "▁A ▁: 4 . 0\n" {
		t.Fatalf("a safe literal punctuation token was rejected: %q, %d", generated, count)
	}
}
