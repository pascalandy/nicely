package client

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestPlayTimeoutIsUnbounded(t *testing.T) {
	if playTimeout != 0 {
		t.Fatalf("playTimeout = %v, want 0 (unbounded playback)", playTimeout)
	}
	if runTimeout <= 0 {
		t.Fatalf("runTimeout = %v, want positive processing timeout", runTimeout)
	}
}

func newMockIPCConn(t *testing.T, deadline time.Time, serve func(net.Conn)) *ipcConn {
	t.Helper()
	clientSide, serverSide := net.Pipe()
	t.Cleanup(func() {
		_ = clientSide.Close()
		_ = serverSide.Close()
	})
	go func() {
		defer func() { _ = serverSide.Close() }()
		serve(serverSide)
	}()
	return &ipcConn{
		conn:            clientSide,
		reader:          bufio.NewReader(clientSide),
		nextID:          1,
		overallDeadline: deadline,
	}
}

func TestWaitInspectReadyDelayedPropertyChange(t *testing.T) {
	conn := newMockIPCConn(t, time.Now().Add(5*time.Second), func(c net.Conn) {
		rd := bufio.NewReader(c)
		for range 3 {
			line, err := rd.ReadBytes('\n')
			if err != nil {
				return
			}
			var req ipcRequest
			if err := json.Unmarshal(line, &req); err != nil {
				return
			}
			cmd, _ := req.Command[0].(string)
			switch cmd {
			case "get_property":
				_, _ = c.Write([]byte(`{"request_id":` + itoa(req.RequestID) + `,"error":"property unavailable"}` + "\n"))
			case "observe_property":
				_, _ = c.Write([]byte(`{"request_id":` + itoa(req.RequestID) + `,"error":"success"}` + "\n"))
				time.Sleep(150 * time.Millisecond)
				_, _ = c.Write([]byte(`{"event":"property-change","id":1,"name":"file-format","data":"wav"}` + "\n"))
			case "unobserve_property":
				_, _ = c.Write([]byte(`{"request_id":` + itoa(req.RequestID) + `,"error":"success"}` + "\n"))
				return
			}
		}
	})
	if err := waitInspectReady(t.Context(), conn, false); err != nil {
		t.Fatalf("waitInspectReady failed on delayed property-change: %v", err)
	}
}

func TestWaitInspectReadyDistinguishesTimeoutFromInvalidMedia(t *testing.T) {
	t.Run("deadline timeout returns IPCFailedError", func(t *testing.T) {
		conn := newMockIPCConn(t, time.Now().Add(200*time.Millisecond), func(c net.Conn) {
			rd := bufio.NewReader(c)
			for range 2 {
				line, err := rd.ReadBytes('\n')
				if err != nil {
					return
				}
				var req ipcRequest
				_ = json.Unmarshal(line, &req)
				cmd, _ := req.Command[0].(string)
				if cmd == "observe_property" {
					_, _ = c.Write([]byte(`{"request_id":` + itoa(req.RequestID) + `,"error":"success"}` + "\n"))
				} else {
					_, _ = c.Write([]byte(`{"request_id":` + itoa(req.RequestID) + `,"error":"property unavailable"}` + "\n"))
				}
			}
			time.Sleep(time.Second)
		})
		err := waitInspectReady(t.Context(), conn, false)
		var ipcErr *IPCFailedError
		if !errors.As(err, &ipcErr) {
			t.Fatalf("expected IPCFailedError on slow-load deadline, got %T: %v", err, err)
		}
	})

	t.Run("end-file error returns InvalidMediaError", func(t *testing.T) {
		conn := newMockIPCConn(t, time.Now().Add(5*time.Second), func(c net.Conn) {
			rd := bufio.NewReader(c)
			for range 2 {
				line, err := rd.ReadBytes('\n')
				if err != nil {
					return
				}
				var req ipcRequest
				_ = json.Unmarshal(line, &req)
				cmd, _ := req.Command[0].(string)
				if cmd == "observe_property" {
					_, _ = c.Write([]byte(`{"request_id":` + itoa(req.RequestID) + `,"error":"success"}` + "\n"))
					_, _ = c.Write([]byte(`{"event":"end-file","reason":"error"}` + "\n"))
					return
				}
				_, _ = c.Write([]byte(`{"request_id":` + itoa(req.RequestID) + `,"error":"property unavailable"}` + "\n"))
			}
		})
		err := waitInspectReady(context.Background(), conn, false)
		var mediaErr *InvalidMediaError
		if !errors.As(err, &mediaErr) {
			t.Fatalf("expected InvalidMediaError on end-file error, got %T: %v", err, err)
		}
	})
}

func itoa(n int) string {
	b, _ := json.Marshal(n)
	return string(b)
}

func TestStagedOutputRejectsAndCleansSideFiles(t *testing.T) {
	dir := t.TempDir()
	dest := filepath.Join(dir, "out.mkv")
	staged, err := stageOutput(dest)
	if err != nil {
		t.Fatal(err)
	}
	defer staged.cleanup()
	if err := os.WriteFile(staged.path, []byte("primary"), 0o600); err != nil {
		t.Fatal(err)
	}
	side := filepath.Join(staged.stageDir, "out.U")
	if err := os.WriteFile(side, []byte("side-plane"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err = staged.publish(t.Context(), true)
	var usage *UsageError
	if !errors.As(err, &usage) {
		t.Fatalf("expected UsageError when side file exists in staging dir, got %T: %v", err, err)
	}
	staged.cleanup()
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 0 {
		t.Fatalf("expected empty destination dir after cleanup, got %v %v", entries, err)
	}
}
