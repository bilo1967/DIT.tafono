package config

import (
 "encoding/json"
 "errors"
 "fmt"
 "os"
 "path/filepath"
 "sync"
)

type ConfigService struct{}

type Preferences struct {
 Palette string `json:"palette"`
 Microphone string `json:"microphone"`
 MeterGain float64 `json:"meterGain"`
}

var preferencesMu sync.Mutex

func defaultPreferences() Preferences {
 return Preferences{Palette:"ocra", MeterGain: 4}
}

func (*ConfigService) LoadPreferences() (Preferences,error) {
 preferencesMu.Lock()
 defer preferencesMu.Unlock()
 prefs:=defaultPreferences()
 err:=ReadJSON("preferences.json",&prefs)
 return prefs,err
}

func (*ConfigService) SavePreference(field, value string) error {
 preferencesMu.Lock()
 defer preferencesMu.Unlock()
 prefs:=defaultPreferences()
 if err:=ReadJSON("preferences.json",&prefs);err!=nil{return err}
 switch field {
 case "palette":
  switch value {
  case "ocra","verde","blu":
   prefs.Palette=value
  default:
   return errors.New("unknown palette")
  }
 case "device":
  prefs.Microphone=value
 default:
  return errors.New("unknown preference")
 }
 return SaveJSON("preferences.json",prefs)
}

func portableConfigPath(executableDir, file string) (string, error) {
 switch file {
 case "preferences.json", "voice-commands.json", "hotwords.json", "hotwords-list.txt", "kroko.json":
  return filepath.Join(executableDir, "config", file), nil
 default:
  return "", fmt.Errorf("unsupported config filename: %s", file)
 }
}

func Path(file string) (string, error) {
 executable, err := os.Executable()
 if err != nil { return "", err }
 return portableConfigPath(filepath.Dir(executable), file)
}

// Ensure writes only missing files; an existing (even malformed)
// configuration is never overwritten. Configuration failures are fatal on start.
func Ensure() error {
 executable, err := os.Executable()
 if err != nil {return err}
 if err := os.MkdirAll(filepath.Join(filepath.Dir(executable),"models"),0700); err != nil {return err}

 for _, item := range []struct {
  file string
  value any
 }{
  {"preferences.json", defaultPreferences()},
  {"voice-commands.json", defaultVoiceCommands()},
 } {
  if err := EnsureFile(item.file, item.value); err != nil { return err }
 }
 return addMeterGainToPreferences()
}

// Add the setting to older files without changing their other fields.
func addMeterGainToPreferences() error {
	var prefs map[string]json.RawMessage
	if err := ReadJSON("preferences.json", &prefs); err != nil || prefs == nil {
		return nil
	}
	if _, exists := prefs["meterGain"]; exists {
		return nil
	}
	gain, err := json.Marshal(defaultPreferences().MeterGain)
	if err != nil {
		return err
	}
	prefs["meterGain"] = gain
	return SaveJSON("preferences.json", prefs)
}

// EnsureFile initializes a configuration file on first use.
func EnsureFile(file string, value any) error {
 path, err := Path(file)
 if err != nil { return err }
 info, err := os.Stat(path)
 if err == nil {
  if info.IsDir() { return fmt.Errorf("%s is a directory", path) }
  return nil
 }
 if !errors.Is(err, os.ErrNotExist) { return err }
 if err := SaveJSON(file, value); err != nil {
  return fmt.Errorf("cannot initialize %s: %w", path, err)
 }
 return nil
}

func ReadJSON(file string, value any) error {
	path, err := Path(file)
	if err != nil { return err }
	data, err := os.ReadFile(path)
	if err != nil { return err }
	if err := json.Unmarshal(data, value); err != nil { return fmt.Errorf("%s: %w", file, err) }
	return nil
}

func SaveJSON(file string, value any) error {
	path, err := Path(file)
	if err != nil { return err }
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil { return err }
	data = append(data, '\n')
	return writePortableFile(path, data)
}

// writePortableFile replaces one portable text or JSON file without truncating it.
func writePortableFile(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil { return err }
	if info, err := os.Stat(path); err == nil {
		if !info.Mode().IsRegular() { return fmt.Errorf("%s is not a regular file", path) }
	} else if !errors.Is(err, os.ErrNotExist) { return err }
	// Atomic rename keeps an interrupted save from truncating the active config.
	tmp, err := os.CreateTemp(dir, ".tafono-*.tmp")
	if err != nil { return err }
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)
	if err := tmp.Chmod(0600); err != nil { tmp.Close(); return err }
	if _, err := tmp.Write(data); err != nil { tmp.Close(); return err }
	if err := tmp.Close(); err != nil { return err }
	// On Windows, os.Rename does not replace an existing destination atomically.
	// Existing file is backed up until the new file has been installed.
	if err := os.Rename(tmpPath, path); err == nil { return nil }
	old := path + ".bak"
	_ = os.Remove(old)
	if err := os.Rename(path, old); err != nil && !errors.Is(err, os.ErrNotExist) { return err }
	if err := os.Rename(tmpPath, path); err != nil {
		_ = os.Rename(old, path)
		return err
	}
	_ = os.Remove(old)
	return nil
}
