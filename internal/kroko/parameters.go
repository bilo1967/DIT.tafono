package kroko

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

var krokoOption = regexp.MustCompile(`^--[a-zA-Z0-9][a-zA-Z0-9_-]*$`)

func loadKrokoParameters(base string) ([]string, error) {
	const filename = "parameters.json"
	data, err := os.ReadFile(filepath.Join(base, "kroko-pro", filename))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	var options map[string]json.RawMessage
	if err := json.Unmarshal(bytes.TrimPrefix(data, []byte{0xef, 0xbb, 0xbf}), &options); err != nil {
		return nil, fmt.Errorf("%s: %w", filename, err)
	}
	if options == nil {
		return nil, fmt.Errorf("%s: expected a JSON object", filename)
	}
	names := make([]string, 0, len(options))
	for name := range options {
		names = append(names, name)
	}
	slices.Sort(names)
	args := make([]string, 0, len(names))
	seen := make(map[string]bool, len(names))
	for _, name := range names {
		if !krokoOption.MatchString(name) {
			return nil, fmt.Errorf("%s: invalid option name %q", filename, name)
		}
		option := strings.ReplaceAll(strings.ToLower(name), "_", "-")
		switch option {
		case "--port", "--model", "--key", "--export-tokens", "--hotwords-report-file":
			return nil, fmt.Errorf("%s: %s is managed by DIT.tafono", filename, option)
		}
		if seen[option] {
			return nil, fmt.Errorf("%s: duplicate option %s", filename, option)
		}
		seen[option] = true
		raw := options[name]
		value := string(raw)
		switch raw[0] {
		case '"':
			if err := json.Unmarshal(raw, &value); err != nil {
				return nil, fmt.Errorf("%s: %s: %w", filename, name, err)
			}
		case '{', '[', 'n':
			return nil, fmt.Errorf("%s: %s requires a string, number or boolean", filename, name)
		}
		if strings.ContainsRune(value, 0) {
			return nil, fmt.Errorf("%s: %s contains a NUL character", filename, name)
		}
		args = append(args, option+"="+value)
	}
	return args, nil
}
