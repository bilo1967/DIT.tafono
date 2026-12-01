package kroko

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestKrokoCatalog(t *testing.T) {
	for id, expected := range map[string]string{
		"64": defaultKrokoModel,
		"128": "Kroko-IT-Community-128-L-Streaming-001.data",
		"pro32": "Kroko-IT-Pro-32-L-Streaming-001.data",
	} {
		model, err := krokoModelForID(id)
		if err != nil || model.ID != expected { t.Fatalf("%s: got %q, %v", id, model.ID, err) }
	}
	if len(krokoCatalog) != 25 { t.Fatalf("unexpected model count: %d", len(krokoCatalog)) }
	if _, err := krokoModelForID("Kroko-JP-Community-64-L-Streaming-001.data"); err == nil {
		t.Fatal("listed an unpublished model")
	}
}

func TestKrokoDownloadAndCancel(t *testing.T) {
	base := t.TempDir()
	model, _ := krokoModelForID("64")
	var data bytes.Buffer
	header := []byte(`{"free":true}`)
	if err := binary.Write(&data, binary.LittleEndian, uint32(len(header))); err != nil { t.Fatal(err) }
	data.Write(header)
	data.WriteString("model payload")
	model.checksum = fmt.Sprintf("%x", sha256.Sum256(data.Bytes()))
	path := model.path(base)
	downloaded := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(data.Bytes())
	}))
	defer downloaded.Close()
	if err := downloadKrokoModel(context.Background(), downloaded.Client(), downloaded.URL, path, model, func(int64,int64){}); err != nil {
		t.Fatal(err)
	}
	if !model.cached(base) { t.Fatal("a completed model was not cached") }

	cancelPath := filepath.Join(base, "cancel.data")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	started := make(chan struct{})
	waiting := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("partial"))
		w.(http.Flusher).Flush()
		close(started)
		<-r.Context().Done()
	}))
	defer waiting.Close()
	go func() { <-started; cancel() }()
	if err := downloadKrokoModel(ctx, waiting.Client(), waiting.URL, cancelPath, model, func(int64,int64){}); err == nil {
		t.Fatal("cancelled download succeeded")
	}
	if _, err := os.Stat(cancelPath); !os.IsNotExist(err) { t.Fatalf("partial model published: %v", err) }
}
