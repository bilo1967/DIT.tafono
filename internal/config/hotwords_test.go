package config

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestHotWordsPlainListRoundTrip(t *testing.T) {
	base := t.TempDir()
	path := filepath.Join(base, "config", "hotwords.json")
	initial, err := LoadPortableHotWords(base)
	if err != nil || initial.Text != "" || initial.Boost != 1.5 {
		t.Fatalf("unexpected defaults: %+v, %v", initial, err)
	}
	value := HotWords{Text: "\ufeff  Gabriele Carioli\r\nUniversità di Bologna\r\nC++\r\n", Boost: 2.5}
	if err := saveHotWords(path, value); err != nil {
		t.Fatal(err)
	}
	want := "Gabriele Carioli\nUniversità di Bologna\nC++"
	list, err := os.ReadFile(filepath.Join(base, "config", "hotwords-list.txt"))
	if err != nil || string(list) != want+"\n" {
		t.Fatalf("list is not plain UTF-8 text: %q, %v", list, err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var settings map[string]float64
	if err := json.Unmarshal(data, &settings); err != nil || len(settings) != 1 || settings["boost"] != 2.5 {
		t.Fatalf("settings should contain only the global bias: %s, %v", data, err)
	}
	loaded, err := LoadPortableHotWords(base)
	if err != nil || loaded.Text != want || loaded.Boost != value.Boost {
		t.Fatalf("round trip changed the list or bias: %+v, %v", loaded, err)
	}
	if err := saveHotWords(path, HotWords{Boost: 2.5}); err != nil {
		t.Fatal(err)
	}
	loaded, err = LoadPortableHotWords(base)
	if err != nil || loaded.Text != "" || loaded.Boost != 2.5 {
		t.Fatalf("clearing the list failed: %+v, %v", loaded, err)
	}
}

func TestHotWordsMigratesLegacyListAndPreservesGlobalBias(t *testing.T) {
	path := filepath.Join(t.TempDir(), "hotwords.json")
	legacy := `{"text":"Giuseppe :4.0\n\nDIT :6\nName:2\nliteral :unknown\nName :0","boost":12.345}`
	if err := os.WriteFile(path, []byte(legacy), 0600); err != nil {
		t.Fatal(err)
	}
	loaded, err := loadHotWords(path)
	want := "Giuseppe\n\nDIT\nName:2\nliteral :unknown\nName :0"
	if err != nil || loaded.Text != want || loaded.Boost != 12.345 {
		t.Fatalf("legacy entries were not preserved: %+v, %v", loaded, err)
	}
	listPath := filepath.Join(filepath.Dir(path), "hotwords-list.txt")
	list, err := os.ReadFile(listPath)
	if err != nil || string(list) != want+"\n" {
		t.Fatalf("unexpected migrated list: %q, %v", list, err)
	}
	settings, err := os.ReadFile(path)
	if err != nil || strings.Contains(string(settings), "text") || strings.Contains(string(settings), ":4.0") {
		t.Fatalf("the legacy list is still embedded in settings: %q, %v", settings, err)
	}
	if err := os.WriteFile(listPath, []byte("\ufeffNew name\r\nDIT :4.0\r\n"), 0600); err != nil {
		t.Fatal(err)
	}
	again, err := loadHotWords(path)
	if err != nil || again.Text != "New name\nDIT :4.0" || again.Boost != 12.345 {
		t.Fatalf("plain text must not be interpreted as the former syntax: %+v, %v", again, err)
	}
}

func TestExistingHotWordsListTakesPrecedenceOverLegacyText(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "hotwords.json")
	legacy := `{"text":"Old name :4.0","boost":0.05}`
	if err := os.WriteFile(path, []byte(legacy), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "hotwords-list.txt"), []byte("Current name\n"), 0600); err != nil {
		t.Fatal(err)
	}
	loaded, err := loadHotWords(path)
	if err != nil || loaded.Text != "Current name" || loaded.Boost != 0.05 {
		t.Fatalf("the current text list was replaced by legacy data: %+v, %v", loaded, err)
	}
	data, err := os.ReadFile(path)
	if err != nil || string(data) != legacy {
		t.Fatalf("loading an existing list rewrote legacy settings: %q, %v", data, err)
	}
}

func TestHotWordsSaveRestoresListIfSettingsCannotBeWritten(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "hotwords.json")
	if err := os.Mkdir(path, 0700); err != nil {
		t.Fatal(err)
	}
	listPath := filepath.Join(dir, "hotwords-list.txt")
	original := "Original name\r\n"
	if err := os.WriteFile(listPath, []byte(original), 0600); err != nil {
		t.Fatal(err)
	}
	if err := saveHotWords(path, HotWords{Text: "Replacement name", Boost: 3}); err == nil {
		t.Fatal("accepted a directory as the settings file")
	}
	list, err := os.ReadFile(listPath)
	if err != nil || string(list) != original {
		t.Fatalf("a failed save changed the original list: %q, %v", list, err)
	}
	if info, err := os.Stat(path); err != nil || !info.IsDir() {
		t.Fatalf("a failed save changed the settings directory: %v", err)
	}
}

func TestInvalidLegacyHotWordsAreNotOverwritten(t *testing.T) {
	for _, data := range []string{`{"text":"Keep me","boost":0}`, `{"text":"Keep me",`} {
		t.Run(data, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "hotwords.json")
			if err := os.WriteFile(path, []byte(data), 0600); err != nil {
				t.Fatal(err)
			}
			if _, err := loadHotWords(path); err == nil {
				t.Fatal("accepted invalid legacy settings")
			}
			unchanged, err := os.ReadFile(path)
			if err != nil || string(unchanged) != data {
				t.Fatalf("invalid settings were overwritten: %q, %v", unchanged, err)
			}
			if _, err := os.Stat(filepath.Join(filepath.Dir(path), "hotwords-list.txt")); !os.IsNotExist(err) {
				t.Fatalf("invalid settings created a list: %v", err)
			}
		})
	}
}

func TestHotWordsBiasValidation(t *testing.T) {
	for _, bias := range []float64{0.05, 0.1, 1.5, 10.123, 20, math.MaxFloat32} {
		if err := (HotWords{Text: "DIT", Boost: bias}).Validate(); err != nil {
			t.Fatalf("a representable legacy bias must be preserved: %g, %v", bias, err)
		}
	}
	for _, bias := range []float64{0, -1, math.NaN(), math.Inf(1), math.MaxFloat64, math.SmallestNonzeroFloat64} {
		if err := (HotWords{Text: "DIT", Boost: bias}).Validate(); err == nil {
			t.Fatalf("accepted invalid bias %g", bias)
		}
	}
	for _, text := range []string{"DIT\x00", "DIT\xff"} {
		if err := (HotWords{Text: text, Boost: 1.5}).Validate(); err == nil {
			t.Fatalf("accepted an invalid text list %q", text)
		}
	}
}
