package client

import (
	"bufio"
	"encoding/json"
	"errors"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestStrictParsersAndJPEGExtension(t *testing.T) {
	if !MatchesFrameOutput("00000001.jpg", "jpeg") {
		t.Fatal("MatchesFrameOutput should match .jpg for jpeg format")
	}
	if _, _, _, err := parseEncodeStats([]byte("[encode] video: encoded 100 bytes\n")); !isRuntime(err) {
		t.Fatalf("expected RUNTIME when muxing overhead is missing, got %v", err)
	}
	if _, _, _, err := parseEncodeStats([]byte("[encode] video: encoded bad bytes\n[encode] muxing overhead 10 bytes\n")); !isRuntime(err) {
		t.Fatalf("expected RUNTIME on malformed video count, got %v", err)
	}
	if _, err := parseListOutput("video-decoders", listSpecs["video-decoders"], []byte("Video decoders:\n  malformed without dash\n")); !isRuntime(err) {
		t.Fatalf("expected RUNTIME on malformed decoder line, got %v", err)
	}
	if _, err := parseListOutput("properties", listSpecs["properties"], []byte("Name\n\n  not a property\n")); !isRuntime(err) {
		t.Fatalf("expected RUNTIME on multi-token property line, got %v", err)
	}
	if _, err := parseListOutput("commands", listSpecs["commands"], []byte("BAD_CMD nope\n")); !isRuntime(err) {
		t.Fatalf("expected RUNTIME on malformed command line, got %v", err)
	}
	if _, err := parseListOutput("keys", listSpecs["keys"], []byte("SPACE\nENTER\n")); !isRuntime(err) {
		t.Fatalf("expected RUNTIME on truncated key list, got %v", err)
	}
}

func TestAtomicPublishPreventsTOCTOUAndPartialFrames(t *testing.T) {
	dir := t.TempDir()
	dest := filepath.Join(dir, "out.mkv")
	staged, err := stageOutput(dest)
	if err != nil {
		t.Fatal(err)
	}
	defer staged.cleanup()
	if err := os.WriteFile(staged.path, []byte("new-data"), 0o600); err != nil {
		t.Fatal(err)
	}
	// Simulate concurrent creation of dest before publication.
	if err := os.WriteFile(dest, []byte("existing"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := staged.publish(false); err == nil {
		t.Fatal("expected OverwriteConflictError on concurrent dest creation")
	} else {
		var conflict *OverwriteConflictError
		if !errors.As(err, &conflict) {
			t.Fatalf("expected OverwriteConflictError, got %T: %v", err, err)
		}
	}
	got, err := os.ReadFile(dest)
	if err != nil || string(got) != "existing" {
		t.Fatalf("concurrent file was altered: %q %v", got, err)
	}

	// Frame publication leaves zero frames when one target is a directory.
	stageDir := t.TempDir()
	outDir := filepath.Join(dir, "frames")
	if err := os.MkdirAll(filepath.Join(outDir, "00000002.png"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{"00000001.png", "00000002.png"} {
		if err := os.WriteFile(filepath.Join(stageDir, n), []byte("png"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := publishFrames(stageDir, outDir, []string{"00000001.png", "00000002.png"}, true); err == nil {
		t.Fatal("expected failure when 00000002.png is an existing directory")
	}
	if _, err := os.Lstat(filepath.Join(outDir, "00000001.png")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("partial frame 00000001.png leaked after error: %v", err)
	}

	// IPC server validation refuses existing regular files.
	regFile := filepath.Join(dir, "regular.txt")
	if err := os.WriteFile(regFile, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := ValidateIPCServer(regFile, "ipc-server"); !isUsage(err) {
		t.Fatalf("expected UsageError for regular file ipc-server, got %v", err)
	}
}

func TestIPCStrictSchemaAndInt64Precision(t *testing.T) {
	// Malformed track (missing id/type) must return RuntimeError.
	c1, s1 := net.Pipe()
	defer func() { _ = c1.Close(); _ = s1.Close() }()
	go func() {
		r := bufio.NewReader(s1)
		line, _ := r.ReadString('\n')
		var req ipcRequest
		_ = json.Unmarshal([]byte(line), &req)
		resp, _ := json.Marshal(map[string]any{
			"request_id": req.RequestID,
			"error":      "success",
			"data":       []map[string]any{{"codec": "h264"}},
		})
		_, _ = s1.Write(append(resp, '\n'))
	}()
	ic := &ipcConn{conn: c1, reader: bufio.NewReader(c1), nextID: 1, overallDeadline: time.Now().Add(5 * time.Second)}
	var tracks []TrackInfo
	if err := readTracks(ic, &tracks); !isRuntime(err) {
		t.Fatalf("expected RuntimeError on track missing id/type, got %v", err)
	}

	// Dynamic 64-bit integer property preserves precision via json.Number.
	c2, s2 := net.Pipe()
	defer func() { _ = c2.Close(); _ = s2.Close() }()
	go func() {
		r := bufio.NewReader(s2)
		line, _ := r.ReadString('\n')
		var req ipcRequest
		_ = json.Unmarshal([]byte(line), &req)
		_, _ = s2.Write([]byte(`{"request_id":1,"error":"success","data":9007199254740993}` + "\n"))
	}()
	ic2 := &ipcConn{conn: c2, reader: bufio.NewReader(c2), nextID: 1, overallDeadline: time.Now().Add(5 * time.Second)}
	val, err := readDynamicProperty(ic2, "test-counter")
	if err != nil {
		t.Fatal(err)
	}
	num, ok := val.(json.Number)
	if !ok || num.String() != "9007199254740993" {
		t.Fatalf("lost 64-bit integer precision: %#v (%T)", val, val)
	}
}
