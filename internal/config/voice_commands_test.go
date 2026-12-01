package config
import "testing"
func TestDITTafonoDefaultVoiceCommands(t *testing.T) {
 commands := defaultVoiceCommands()
 if len(commands) != 22 { t.Fatalf("expected 22 DIT.tafono commands, got %d",len(commands)) }
 if commands[0].Trigger != "a capo" || commands[0].Replacement != "\n" { t.Fatal("first command does not preserve newline") }
 if commands[2].Replacement != "\n\n" { t.Fatal("paragraph replacement must be two newlines") }
 if err := validateVoiceCommands(commands); err != nil { t.Fatal(err) }
}

func TestDefaultCurlyQuotesAndLegacyUpdate(t *testing.T) {
 defaults:=defaultVoiceCommands()
 var open,close string
 for _,item:=range defaults {
  if item.Trigger=="virgolette apri" {open=item.Replacement}
  if item.Trigger=="virgolette chiudi" {close=item.Replacement}
 }
 if open!=" “" || close!="”" {t.Fatalf("unexpected quotes: %q %q",open,close)}
 legacy:=[]VoiceCommand{
  {Trigger:"virgolette apri",Replacement:" \""},
  {Trigger:"virgolette chiudi",Replacement:"\" "},
  {Trigger:"virgolette apri",Replacement:"<<"},
 }
 upgradeLegacyQuoteCommands(legacy)
 if legacy[0].Replacement!=" “" || legacy[1].Replacement!="”" || legacy[2].Replacement!="<<" {
  t.Fatalf("unexpected migration: %+v",legacy)
 }
}
