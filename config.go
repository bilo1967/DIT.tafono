package main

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
}

var preferencesMu sync.Mutex

func defaultPreferences() Preferences {
 return Preferences{Palette:"ocra"}
}

func (*ConfigService) LoadPreferences() (Preferences,error) {
 preferencesMu.Lock()
 defer preferencesMu.Unlock()
 prefs:=defaultPreferences()
 err:=readJSON("preferences.json",&prefs)
 return prefs,err
}

func (*ConfigService) SavePreference(field, value string) error {
 preferencesMu.Lock()
 defer preferencesMu.Unlock()
 prefs:=defaultPreferences()
 if err:=readJSON("preferences.json",&prefs);err!=nil{return err}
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
 return saveJSON("preferences.json",prefs)
}

func (s *ConfigService) SetKrokoModel(model string) error {
 cfg,err:=loadKrokoConfig()
 if err!=nil{return err}
 cfg.Model=model
 return s.SaveKroko(cfg)
}

func portableConfigPath(executableDir, file string) (string, error) {
 switch file {
 case "preferences.json", "voice-commands.json", "kroko.json":
  return filepath.Join(executableDir, "config", file), nil
 default:
  return "", fmt.Errorf("unsupported config filename: %s", file)
 }
}

func configPath(file string) (string, error) {
 executable, err := os.Executable()
 if err != nil { return "", err }
 return portableConfigPath(filepath.Dir(executable), file)
}

// ensurePortableConfig writes only missing files; an existing (even malformed)
// configuration is never overwritten. Configuration failures are fatal on start.
func ensurePortableConfig() error {
 executable, err := os.Executable()
 if err != nil {return err}
 if err := os.MkdirAll(filepath.Join(filepath.Dir(executable),"models"),0700); err != nil {return err}

 for _, item := range []struct {
  file string
  value any
 }{
  {"preferences.json", defaultPreferences()},
  {"voice-commands.json", defaultVoiceCommands()},
  {"kroko.json", defaultKrokoConfig()},
 } {
  path, err := configPath(item.file)
  if err != nil { return err }
  info, err := os.Stat(path)
  if err == nil {
   if info.IsDir() { return fmt.Errorf("%s is a directory", path) }
   continue
  }
  if !errors.Is(err, os.ErrNotExist) { return err }
  if err := saveJSON(item.file, item.value); err != nil {
   return fmt.Errorf("cannot initialize %s: %w", path, err)
  }
 }
 return nil
}

func readJSON(file string, value any) error {
	path, err := configPath(file)
	if err != nil { return err }
	data, err := os.ReadFile(path)
	if err != nil { return err }
	if err := json.Unmarshal(data, value); err != nil { return fmt.Errorf("%s: %w", file, err) }
	return nil
}

func saveJSON(file string, value any) error {
	path, err := configPath(file)
	if err != nil { return err }
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil { return err }
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil { return err }
	data = append(data, '\n')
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
