package kroko

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/bilo1967/DIT.tafono/internal/config"
	"github.com/gorilla/websocket"
	"github.com/wailsapp/wails/v3/pkg/application"
)

// Kroko loads weights once when the process starts. Each dictation opens a
// separate WebSocket stream while the selected process stays resident.
type krokoProcess struct {
	command *exec.Cmd
	address string
	done chan struct{}
	hotWords HotWordsStatus
}

func (p *krokoProcess) close() {
	_ = p.command.Process.Kill()
	<-p.done
}

func (p *krokoProcess) connect(ctx context.Context) (*websocket.Conn, error) {
	dialer := websocket.Dialer{HandshakeTimeout: time.Second}
	socket, _, err := dialer.DialContext(ctx, p.address, nil)
	return socket, err
}

type krokoCapabilities struct {
	exportTokens   bool
	hotWordsReport bool
}

func readKrokoCapabilities(ctx context.Context, runtime string) krokoCapabilities {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, runtime, "--help")
	command.Dir = filepath.Dir(runtime)
	hideKrokoProConsole(command)
	output, _ := command.CombinedOutput()
	return krokoCapabilities{
		exportTokens: strings.Contains(string(output), "--export-tokens"),
		hotWordsReport: strings.Contains(string(output), "--hotwords-report-file"),
	}
}

func startKrokoProcess(ctx context.Context, base string, model krokoModel, cfg KrokoConfig) (*krokoProcess, error) {
	binaryPath := filepath.Join(base, "kroko-pro", krokoServerName)
	if _, err := os.Stat(binaryPath); err != nil { return nil, fmt.Errorf("local Kroko runtime: %w", err) }
	extraArgs, err := loadKrokoParameters(base)
	if err != nil { return nil, err }
	var key string
	if model.Pro {
		key, err = config.ReadKrokoProKey()
		if err != nil { return nil, err }
	}
	capabilities := readKrokoCapabilities(ctx, binaryPath)
	exporter := ""
	if capabilities.exportTokens { exporter = binaryPath }
	vocabulary, vocabularyErr := loadModelVocabulary(ctx, model, base, exporter, key)
	status := HotWordsStatus{Model: model.ID, Mode: "off", VocabularySize: len(vocabulary)}
	if vocabularyErr != nil {
		status.VocabularyWarning = vocabularyErr.Error()
	}
	extraArgs, report, expected, cleanup := prepareHotWords(base, filepath.Dir(model.path(base)), extraArgs, vocabulary, capabilities.hotWordsReport, &status)
	cleanupOnReturn := true
	defer func() {
		if cleanupOnReturn { cleanup() }
	}()
	if err := ctx.Err(); err != nil { return nil, err }
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil { return nil, err }
	port := listener.Addr().(*net.TCPAddr).Port
	_ = listener.Close()
	args := []string{fmt.Sprintf("--port=%d", port), "--model=" + model.path(base)}
	args = append(args, krokoProEndpointArgs(cfg)...)
	if model.Pro {
		args = append(args, "--key="+key, "--print-args=false")
	}
	if err := ctx.Err(); err != nil { return nil, err }
	args = append(args, extraArgs...)
	command := exec.Command(binaryPath, args...)
	command.Dir = filepath.Dir(binaryPath)
	if len(extraArgs) != 0 {
		command.Dir = base
	}
	hideKrokoProConsole(command)
	if err := command.Start(); err != nil { return nil, fmt.Errorf("starting local Kroko: %w", err) }
	process := &krokoProcess{command: command, address: fmt.Sprintf("ws://127.0.0.1:%d", port), done: make(chan struct{})}
	cleanupOnReturn = false
	go func() {
		_ = command.Wait()
		cleanup()
		close(process.done)
	}()
	waitCtx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	tick := time.NewTicker(120*time.Millisecond)
	defer tick.Stop()
	for {
		socket, err := process.connect(waitCtx)
		if err == nil {
			_ = socket.WriteControl(websocket.CloseMessage, nil, time.Now().Add(time.Second))
			_ = socket.Close()
			if report != "" {
				confirmHotWords(report, expected, &status)
			}
			process.hotWords = status
			return process, nil
		}
		select {
		case <-tick.C:
		case <-process.done:
			if len(extraArgs) != 0 {
				return nil, errors.New("Kroko exited while loading the model. Check kroko-pro/parameters.json, the model, runtime and Pro key.")
			}
			return nil, errors.New("Kroko exited while loading the model. Check the model, runtime and Pro key.")
		case <-waitCtx.Done():
			process.close()
			return nil, fmt.Errorf("waiting for Kroko: %w", waitCtx.Err())
		}
	}
}

func runKrokoAudio(conn *application.StreamConn, process *krokoProcess, model krokoModel) error {
	socket, err := process.connect(conn.Context())
	if err != nil { return fmt.Errorf("connecting to local Kroko: %w", err) }
	defer socket.Close()

	results := make(chan error, 1)
	go func() {
		for {
			_, message, err := socket.ReadMessage()
			if err != nil { results <- err; return }
			if string(message) == "Done!" { results <- nil; return }
			var result struct {
				Text string `json:"text"`
				Type string `json:"type"`
				IsFinal bool `json:"is_final"`
			}
			if json.Unmarshal(message, &result) != nil { continue }
			packet := map[string]string{"type": "interim", "text": result.Text}
			if result.IsFinal || result.Type == "final" {
				if result.Text == "" { continue }
				packet["type"] = "final"
				// The pinned server builds text from the original symbols. Leading
				// whitespace distinguishes word boundaries from split words.
				packet["tokenText"] = result.Text
			}
			if err := conn.SendJSON(packet); err != nil { results <- err; return }
		}
	}()

	if err := conn.SendJSON(map[string]string{"type":"ready", "model":model.Label, "language":model.Language}); err != nil { return err }
	for {
		frame, err := conn.Receive()
		if err != nil { return nil }
		if len(frame) == 1 && frame[0] == 1 { break }
		if len(frame) == 0 || len(frame)%2 != 0 { continue }
		audio := make([]byte, len(frame)*2)
		for index := 0; index < len(frame)/2; index++ {
			sample := float32(int16(binary.LittleEndian.Uint16(frame[index*2:]))) / 32768
			binary.LittleEndian.PutUint32(audio[index*4:], math.Float32bits(sample))
		}
		_ = socket.SetWriteDeadline(time.Now().Add(5*time.Second))
		if err := socket.WriteMessage(websocket.BinaryMessage, audio); err != nil { return err }
	}
	_ = socket.SetWriteDeadline(time.Now().Add(5*time.Second))
	if err := socket.WriteMessage(websocket.TextMessage, []byte("Done")); err != nil { return err }
	timer := time.NewTimer(6*time.Second)
	defer timer.Stop()
	select {
	case err := <-results:
		if err != nil { return err }
	case <-conn.Context().Done():
		return nil
	case <-timer.C:
		return errors.New("Kroko did not finish the current stream")
	}
	return conn.SendJSON(map[string]string{"type":"done"})
}
