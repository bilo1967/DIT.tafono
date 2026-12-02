package kroko

import (
	"context"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func TestCommunityOnResidentKrokoServer(t *testing.T) {
	base := os.Getenv("DIT_TAFONO_KROKO_SMOKE")
	if base == "" { t.Skip("set DIT_TAFONO_KROKO_SMOKE to the portable package directory") }
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
	defer cancel()
	model, err := krokoModelForID(defaultKrokoModel)
	if err != nil { t.Fatal(err) }
	if !model.cached(base) {
		if err := downloadKrokoModel(ctx, http.DefaultClient, model.url(), model.path(base), model, func(int64, int64){}); err != nil { t.Fatal(err) }
	}
	configPath := filepath.Join(base, "config", "hotwords.json")
	configFile, err := os.OpenFile(configPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil { t.Fatal("the smoke test requires a separate portable copy: ", err) }
	t.Cleanup(func() { _ = os.Remove(configPath) })
	_, writeErr := configFile.WriteString(`{"text":"KARRAMBAKESORPRESA :4.0","boost":1.5}`)
	closeErr := configFile.Close()
	if writeErr != nil || closeErr != nil { t.Fatalf("writing smoke-test hot words: %v %v", writeErr, closeErr) }
	process, err := startKrokoProcess(ctx, base, model, defaultKrokoConfig())
	if err != nil { t.Fatal(err) }
	defer process.close()
	runtime := filepath.Join(base, "kroko-pro", krokoServerName)
	capabilities := readKrokoCapabilities(ctx, runtime)
	status := process.hotWords
	if status.VocabularySize != 650 || len(status.Entries) != 1 {
		t.Fatalf("hot words were not prepared: %+v", status)
	}
	if capabilities.hotWordsReport && (status.Mode != "loaded" || status.Loaded == 0) {
		t.Fatalf("hot words not confirmed: %+v", status)
	}
	if !capabilities.hotWordsReport && status.Mode != "unconfirmed" {
		t.Fatalf("legacy runtime should report an unconfirmed state: %+v", status)
	}
	if _, err := os.Stat(model.path(base) + ".vocabulary.json"); err != nil { t.Fatal(err) }
	// This is also the export path used by the app for licensed Pro models.
	if capabilities.exportTokens {
		exported := filepath.Join(t.TempDir(), "vocabulary.txt")
		command := exec.CommandContext(ctx, runtime, "--model="+model.path(base), "--export-tokens="+exported)
		if out, err := command.CombinedOutput(); err != nil { t.Fatalf("exporting tokens: %v\n%s", err, out) }
		vocabulary, err := os.ReadFile(exported)
		if err != nil { t.Fatal(err) }
		if tokens, err := parseKrokoTokens(string(vocabulary)); err != nil || len(tokens) != 650 {
			t.Fatalf("export returned %d tokens: %v", len(tokens), err)
		}
	}
	for session := 1; session <= 2; session++ {
		err := func() error {
			socket, err := process.connect(ctx)
			if err != nil { return err }
			defer socket.Close()
			_ = socket.SetReadDeadline(time.Now().Add(20*time.Second))
			_ = socket.SetWriteDeadline(time.Now().Add(5*time.Second))
			if err := socket.WriteMessage(websocket.BinaryMessage, make([]byte, 16000*4)); err != nil { return err }
			if err := socket.WriteMessage(websocket.TextMessage, []byte("Done")); err != nil { return err }
			for {
				_, result, err := socket.ReadMessage()
				if err != nil { return err }
				if string(result) == "Done!" { return nil }
			}
		}()
		if err != nil { t.Fatalf("session %d: %v", session, err) }
	}
	select {
	case <-process.done:
		t.Fatal("the model server exited between or after sessions")
	default:
	}
}
