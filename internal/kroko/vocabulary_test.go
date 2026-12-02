package kroko

import (
	"bytes"
	"context"
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/bilo1967/DIT.tafono/internal/config"
)

func TestCommunityVocabularyCache(t *testing.T) {
	base := t.TempDir()
	model := krokoModel{ID: "test.data"}
	path := model.path(base)
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	writeFixture := func(tokens string) {
		t.Helper()
		var archive bytes.Buffer
		for _, block := range []string{`{"free":true}`, "encoder", "decoder", "joiner", tokens} {
			if err := binary.Write(&archive, binary.LittleEndian, uint32(len(block))); err != nil {
				t.Fatal(err)
			}
			archive.WriteString(block)
		}
		if err := os.WriteFile(path, archive.Bytes(), 0600); err != nil {
			t.Fatal(err)
		}
	}
	load := func(want string) {
		t.Helper()
		tokens, err := loadModelVocabulary(context.Background(), model, base, "", "")
		if got := tokens[want]; err != nil || got != 1 || len(tokens) != 2 {
			t.Fatalf("expected %q in vocabulary, got %v, %v", want, tokens, err)
		}
	}
	writeFixture("<blk> 0\n▁A 1\n")
	load("▁A")
	first, err := os.Stat(path + ".vocabulary.json")
	if err != nil {
		t.Fatal(err)
	}
	load("▁A")
	again, err := os.Stat(path + ".vocabulary.json")
	if err != nil || !os.SameFile(first, again) {
		t.Fatalf("cached vocabulary was not reused: %v", err)
	}
	writeFixture("<blk> 0\n▁B 1\n")
	later := time.Now().Add(time.Second)
	if err := os.Chtimes(path, later, later); err != nil {
		t.Fatal(err)
	}
	load("▁B")
	writeFixture("<blk> 0\n▁B 0\n")
	if _, err := loadModelVocabulary(context.Background(), model, base, "", ""); err == nil {
		t.Fatal("accepted duplicate token ID")
	}
}

func TestCompileHotWordsPreservesWrittenCaseAndReportsUnrepresentableEntries(t *testing.T) {
	tokens, err := parseKrokoTokens("<blk> 0\n▁ 1\nDIT 2\nD 3\nIT 4\n▁DIT 5\n")
	if err != nil {
		t.Fatal(err)
	}
	words := config.HotWords{Text: "DIT\n\ndit", Boost: 2}
	rows, generated, count := compileHotWords(words, tokens)
	if count != 3 || len(rows) != 2 || rows[0].Score != 2 || rows[0].Sequences[0] != "▁DIT" || strings.Contains(generated, ":") {
		t.Fatalf("unexpected compiled phrases: %v, %q, %d", rows, generated, count)
	}
	if rows[1].Line != 3 || rows[1].Error == "" || strings.Contains(generated, "dit") {
		t.Fatalf("unexpected rejected line or output: %v, %q", rows[1], generated)
	}
}
