package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestHotWordsSharedFormat(t *testing.T) {
	base := t.TempDir()
	path := filepath.Join(base, "config", "hotwords.json")
	initial, err := LoadPortableHotWords(base)
	if err != nil || initial.Boost != 1.5 || initial.Text != "" || initial.Tokenization != "dynamic" {
		t.Fatalf("defaults: %+v, %v", initial, err)
	}
	words := HotWords{Text: "Giuseppe\nUnione Ciechi\nCechi\ncechi", Boost: 2.5, Tokenization: "greedy",
		Biases: map[string]float64{"Unione Ciechi": 2, "Cechi": -0.75, "cechi": 0}}
	if err := saveHotWords(path, words); err != nil {
		t.Fatal(err)
	}
	got, err := LoadPortableHotWords(base)
	if err != nil || !reflect.DeepEqual(got, words) {
		t.Fatalf("round trip: %+v, %v", got, err)
	}
	data, err := os.ReadFile(path)
	if err != nil { t.Fatal(err) }
	var saved hotWordsFile
	if err := json.Unmarshal(data, &saved); err != nil { t.Fatal(err) }
	if len(saved.Entries) != 4 || saved.Entries[0].Bias != nil || saved.Entries[2].Bias == nil ||
		*saved.Entries[2].Bias != -0.75 || saved.Entries[3].Bias == nil || *saved.Entries[3].Bias != 0 {
		t.Fatalf("individual bias encoding: %s", data)
	}
	if err := saveHotWords(path, HotWords{Boost: 1.5}); err != nil { t.Fatal(err) }
	got, err = loadHotWords(path)
	if err != nil || got.Text != "" || len(got.Biases) != 0 { t.Fatalf("clear: %+v, %v", got, err) }
}

func TestHotWordsOldFormatStartsEmpty(t *testing.T) {
	path := filepath.Join(t.TempDir(), "hotwords.json")
	if err := os.WriteFile(path, []byte(`{"boost":3}`), 0600); err != nil { t.Fatal(err) }
	if err := os.WriteFile(filepath.Join(filepath.Dir(path), "hotwords-list.txt"), []byte("Old name\n"), 0600); err != nil { t.Fatal(err) }
	got, err := loadHotWords(path)
	if err != nil || got.Text != "" || got.Boost != 1.5 { t.Fatalf("old format: %+v, %v", got, err) }
}

func TestHotWordsInvalidSettings(t *testing.T) {
	path := filepath.Join(t.TempDir(), "hotwords.json")
	for _, value := range []HotWords{
		{Text:"DIT", Boost:1.5, Biases:map[string]float64{"DIT":-5.01}},
		{Text:"DIT", Boost:1.5, Tokenization:"unknown"},
		{Text:"DIT", Boost:0},
	} {
		if err := saveHotWords(path, value); err == nil { t.Fatalf("accepted %+v", value) }
	}
	for _, data := range []string{
		`{"boost":1.5,"entries":[{"text":"DIT","bias":-6}]}`,
		`{"boost":1.5,"entries":[{"text":"DIT","bias":0},{"text":"DIT"}]}`,
		`{"boost":1.5,"entries":null}`,
		`{"entries":[{"text":"x\ny"}]}`,
	} {
		if err := os.WriteFile(path, []byte(data), 0600); err != nil { t.Fatal(err) }
		if _, err := loadHotWords(path); err == nil { t.Fatalf("accepted %s", data) }
	}
}
