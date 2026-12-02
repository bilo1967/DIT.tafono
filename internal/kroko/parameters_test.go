package kroko

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestLoadKrokoParameters(t *testing.T) {
	base := t.TempDir()
	dir := filepath.Join(base, "kroko-pro")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if args, err := loadKrokoParameters(base); err != nil || len(args) != 0 {
		t.Fatalf("missing file: args=%q, err=%v", args, err)
	}
	for _, test := range []struct {
		name string
		json string
		want []string
	}{
		{"empty", "{}", []string{}},
		{"Windows path and UTF-8 BOM", "\ufeff{\"--hotwords-file\":\"config\\\\hotwords.txt\"}", []string{"--hotwords-file=config\\hotwords.txt"}},
		{"scalars", "{\"--hotwords-file\":\"config/my words.txt\",\"--hotwords-score\":3.0,\"--enable-endpoint\":false}", []string{
			"--enable-endpoint=false", "--hotwords-file=config/my words.txt", "--hotwords-score=3.0",
		}},
		{"invalid JSON", "{", nil},
		{"non-object", "null", nil},
		{"non-scalar", "{\"--hotwords-file\":[\"words.txt\"]}", nil},
		{"managed option", "{\"--PORT\":6006}", nil},
		{"invalid option name", "{\"--hotwords-file=value\":\"words.txt\"}", nil},
	} {
		t.Run(test.name, func(t *testing.T) {
			if err := os.WriteFile(filepath.Join(dir, "parameters.json"), []byte(test.json), 0600); err != nil {
				t.Fatal(err)
			}
			args, err := loadKrokoParameters(base)
			if test.want == nil {
				if err == nil {
					t.Fatal("expected invalid parameters to be rejected")
				}
				return
			}
			if err != nil || !slices.Equal(args, test.want) {
				t.Fatalf("got args=%q, err=%v, want %q", args, err, test.want)
			}
		})
	}
}
