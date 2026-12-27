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

	"github.com/pascalandy/nicely/sdk/platform"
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
	if _, err := staged.publish(t.Context(), false); err == nil {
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
	before, err := platform.OutputEntries(outDir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := publishFrames(t.Context(), stageDir, outDir, []string{"00000001.png", "00000002.png"}, true, before); err == nil {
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

func TestPlayItemDiagnosticsUseSingleTable(t *testing.T) {
	stdout := []byte(
		"Playing: ok.mp4\n" +
			"VO: [null] 160x120 yuv420p\n" +
			"Playing: missing.mp4\n" +
			"[file] Cannot open file 'missing.mp4': No such file or directory\n" +
			"Failed to open missing.mp4.\n" +
			"Playing: unreadable.mp4\n" +
			"[file] Cannot open file 'unreadable.mp4': Permission denied\n" +
			"Failed to open unreadable.mp4.\n" +
			"Playing: bad.txt\n" +
			"Failed to recognize file format.\n",
	)
	items := parsePlayItems(stdout, "", true)
	if len(items) != 4 {
		t.Fatalf("got %d items, want 4", len(items))
	}
	if !items[0].OK || items[0].VideoWidth != 160 {
		t.Fatalf("item 0 should be ok: %#v", items[0])
	}
	if items[1].OK || items[1].ErrorCode != CodeFileNotFound {
		t.Fatalf("item 1 should be %s: %#v", CodeFileNotFound, items[1])
	}
	if items[2].OK || items[2].ErrorCode != CodeInvalidMedia {
		t.Fatalf("permission-denied item 2 should be %s, not %s: %#v", CodeInvalidMedia, CodeFileNotFound, items[2])
	}
	if items[3].OK || items[3].ErrorCode != CodeInvalidMedia {
		t.Fatalf("corrupt item 3 should be %s: %#v", CodeInvalidMedia, items[3])
	}
	// Verify mapExit also classifies Permission denied as MPV_INVALID_MEDIA rather than MPV_FILE_NOT_FOUND.
	permErr := mapExit(modePlay, rawResult{
		exit:   2,
		stdout: []byte("[file] Cannot open file 'secret.mp4': Permission denied\nFailed to open secret.mp4.\n"),
	})
	var coded interface{ Code() string }
	if !errors.As(permErr, &coded) || coded.Code() != CodeInvalidMedia {
		t.Fatalf("permission-denied mapExit = %v, want %s", permErr, CodeInvalidMedia)
	}
	if got := parseSelectedSubTrack([]byte("● Subs   --sid=1  'srt' (subrip) [external]\n")); got != 1 {
		t.Fatalf("parseSelectedSubTrack = %d, want 1", got)
	}
	// Verify format name matching supports exact and comma-separated muxer aliases.
	fmts := []ListItem{{Name: "matroska"}, {Name: "stream_segment,ssegment"}}
	if !hasFormatName(fmts, "matroska") || !hasFormatName(fmts, "ssegment") || hasFormatName(fmts, "nosuchfmt") {
		t.Fatal("hasFormatName misclassified container format")
	}
	// Verify new staged outputs respect process umask rather than forcing 0600.
	modeDir := t.TempDir()
	refFile, err := os.OpenFile(filepath.Join(modeDir, "ref.mkv"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o666)
	if err != nil {
		t.Fatal(err)
	}
	refInfo, err := refFile.Stat()
	_ = refFile.Close()
	if err != nil {
		t.Fatal(err)
	}
	newDest := filepath.Join(modeDir, "new.mkv")
	st, err := stageOutput(newDest)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(st.path, []byte("ok"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := st.publish(t.Context(), false); err != nil {
		t.Fatal(err)
	}
	pubInfo, err := os.Stat(newDest)
	if err != nil {
		t.Fatal(err)
	}
	if pubInfo.Mode().Perm() != refInfo.Mode().Perm() {
		t.Fatalf("new output mode = %#o, want process umask mode %#o", pubInfo.Mode().Perm(), refInfo.Mode().Perm())
	}
}
