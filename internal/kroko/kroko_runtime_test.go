package kroko

import (
	"context"
	"net/http"
	"os"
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
	process, err := startKrokoProcess(ctx, base, model, defaultKrokoConfig())
	if err != nil { t.Fatal(err) }
	defer process.close()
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
