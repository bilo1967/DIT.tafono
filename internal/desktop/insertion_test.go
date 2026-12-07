package desktop

import (
	"errors"
	"reflect"
	"testing"
)

func TestInsertionLedgerIgnoresReplayedPrefixes(t *testing.T) {
	var l insertionLedger
	var writes []string
	send := func(text string) (bool, error) {
		writes = append(writes, text)
		return true, nil
	}
	for _, prefix := range []string{"Una", "Una", "Una frase", "Una", "Una frase", "Una frase è qui", "Una frase è qui"} {
		if ok, err := l.write(prefix, send); !ok || err != nil {
			t.Fatalf("%q: %v, %v", prefix, ok, err)
		}
	}
	if !reflect.DeepEqual(writes, []string{"Una", " frase", " è qui"}) {
		t.Fatalf("replayed text: %q", writes)
	}
}

func TestInsertionLedgerDeferredAndFailedWrites(t *testing.T) {
	var l insertionLedger
	if ok, err := l.write("Una", func(string) (bool, error) { return false, nil }); ok || err != nil {
		t.Fatalf("deferral: %v, %v", ok, err)
	}
	if ok, err := l.write("Un altro", func(text string) (bool, error) {
		if text != "Un altro" { t.Fatalf("deferred text was lost: %q", text) }
		return true, nil
	}); !ok || err != nil { t.Fatalf("retry: %v, %v", ok, err) }
	if _, err := l.write("Un altro testo", func(string) (bool, error) {
		return false, errors.New("partial SendInput")
	}); err == nil { t.Fatal("partial failure was ignored") }
	if _, err := l.write("Un altro testo", func(string) (bool, error) {
		t.Fatal("uncertain write was retried")
		return true, nil
	}); err == nil { t.Fatal("failed ledger was reused") }
}

func TestInsertionLedgerRejectsRevision(t *testing.T) {
	var l insertionLedger
	send := func(string) (bool, error) { return true, nil }
	if _, err := l.write("Una frase", send); err != nil { t.Fatal(err) }
	if _, err := l.write("Una storia", func(string) (bool, error) {
		t.Fatal("revision must not append anything")
		return true, nil
	}); err == nil { t.Fatal("revision accepted") }
}
