package config

import (
  "errors"
  "fmt"
  "os"
  "strings"
)

// VoiceCommand is the portable equivalent of DIT.tafono's tagwords {t, r}.
// Both fields are persisted verbatim, including leading/trailing whitespace.
type VoiceCommand struct {
  Trigger string `json:"t"`
  Replacement string `json:"r"`
}

// VoiceCommandsService handles an independently editable voice-commands.json file.
type VoiceCommandsService struct{}

// Default commands are taken from DIT.tafono's validated tagwords array.
func defaultVoiceCommands() []VoiceCommand {
  return []VoiceCommand{
    {"a capo", "\n"}, {"altra riga", "\n"}, {"altro paragrafo", "\n\n"},
    {"lettera maiuscola", "#M"}, {"punto fermo", ". "},
    {"punto e virgola", "; "}, {"virgola", ", "}, {"due punti", ": "},
    {"parentesi aperta", "("}, {"parentesi chiusa", ")"},
    {"trattino", " - "}, {"percento", "% "},
    {"virgolette apri", " “"}, {"virgolette chiudi", "”"},
    {"punto esclamativo", "! "}, {"punto interrogativo", "? "},
    {"sbarretta", " / "}, {"sbarretta inversa", " \\ "},
    {"segno più", " + "}, {"a commerciale", "@"},
    {"e commerciale", "&"}, {"puntini di sospensione", "…"},
  }
}

func validateVoiceCommands(list []VoiceCommand) error {
  if len(list) > 300 { return errors.New("too many voice commands (maximum 300)") }
  for i, item := range list {
    if strings.TrimSpace(item.Trigger) == "" { return fmt.Errorf("command %d: empty trigger", i+1) }
    if len(item.Trigger) > 160 || len(item.Replacement) > 300 { return fmt.Errorf("command %d is too long", i+1) }
  }
  return nil
}

// Update only unchanged legacy quote defaults; preserve customized replacements.
func upgradeLegacyQuoteCommands(items []VoiceCommand) {
 for i := range items {
  switch {
  case items[i].Trigger=="virgolette apri" && items[i].Replacement==" \"":
   items[i].Replacement=" “"
  case items[i].Trigger=="virgolette chiudi" && items[i].Replacement=="\" ":
   items[i].Replacement="”"
  }
 }
}

func (*VoiceCommandsService) Load() ([]VoiceCommand, error) {
 var items []VoiceCommand
 err := ReadJSON("voice-commands.json", &items)
 if errors.Is(err, os.ErrNotExist) { return defaultVoiceCommands(), nil }
 if err != nil { return nil, err }
 if items == nil { return nil, errors.New("voice-commands.json must contain a JSON array") }
 if err := validateVoiceCommands(items); err != nil { return nil, err }
 upgradeLegacyQuoteCommands(items)
 return items, nil
}

func (*VoiceCommandsService) Save(items []VoiceCommand) error {
 if err := validateVoiceCommands(items); err != nil { return err }
 return SaveJSON("voice-commands.json", items)
}
