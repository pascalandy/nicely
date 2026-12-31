package eagle

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/pascalandy/nicely/providers/eagle/batch"
	"github.com/pascalandy/nicely/providers/eagle/client"
	"github.com/pascalandy/nicely/providers/eagle/eaglefake"
	"github.com/pascalandy/nicely/sdk/provider"
)

func minimalValidWebP() []byte {
	// Valid 24-byte RIFF/WEBP/VP8X container passing header and size validation.
	buf := make([]byte, 24)
	copy(buf[0:4], "RIFF")
	binary.LittleEndian.PutUint32(buf[4:8], uint32(len(buf)-8))
	copy(buf[8:12], "WEBP")
	copy(buf[12:16], "VP8X")
	binary.LittleEndian.PutUint32(buf[16:20], 4)
	return buf
}

func TestWebPFallsBackToOriginalWhenThumbnailEndpointFails(t *testing.T) {
	isolateEnv(t)
	printer := testPrinter(t)
	libDir := t.TempDir()
	srv := eaglefake.New(libDir)
	t.Cleanup(srv.Close)
	srv.Folders = []client.EagleFolder{{ID: "F1", Name: "WebPBatch"}}
	srv.FailThumbStatus = 500

	webpBytes := minimalValidWebP()
	for i := range 7 {
		id := fmt.Sprintf("W%d", i+1)
		_ = srv.AddItem(client.EagleItem{ID: id, Name: id, Ext: "webp", Folders: []string{"F1"}}, 0, "", 0, 0, false)
		dir := filepath.Join(libDir, "images", id+".info")
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, id+".webp"), webpBytes, 0o600); err != nil {
			t.Fatal(err)
		}
	}

	out := handleDescribe(t.Context(), provider.Call{
		Path: "eagle describe",
		Flags: map[string]string{
			"folder": "WebPBatch", "tag": "ai-described", "model": "qwen/qwen4-35b-a3b",
			"retries": "0", "eagle-url": srv.EagleServer.URL, "lm-url": srv.LMServer.URL,
		},
		JSON: true, Printer: printer,
	})
	if len(out.Errors) != 0 {
		t.Fatalf("valid WebP items failed when thumbnail endpoint returned 500: %+v", out.Errors)
	}
	res := out.Data.(batch.RunResult)
	if res.Counts.Described != 7 || res.Counts.Failed != 0 || res.StoppedEarly {
		t.Fatalf("expected all 7 WebP items described, got %+v", res)
	}
}

func TestOverallTimeoutErrorCodesAndHumanStopReason(t *testing.T) {
	isolateEnv(t)
	printer := testPrinter(t)
	srv := eaglefake.New(t.TempDir())
	t.Cleanup(srv.Close)
	srv.Folders = []client.EagleFolder{{ID: "F1", Name: "Deadlines"}}
	for _, id := range []string{"D1", "D2", "D3"} {
		_ = srv.AddItem(client.EagleItem{ID: id, Name: id, Ext: "png", Folders: []string{"F1"}}, 0, "", 32, 32, false)
	}

	// R2: --timeout expiring during Eagle scan maps to EAGLE_UNREACHABLE.
	srv.HangEagle["/api/v2/folder/get"] = 2 * time.Second
	eagleOut := handleDescribe(t.Context(), provider.Call{
		Path: "eagle describe",
		Flags: map[string]string{
			"folder": "Deadlines", "tag": "ai-described", "model": "qwen/qwen4-35b-a3b",
			"timeout": "120ms", "retries": "2",
			"eagle-url": srv.EagleServer.URL, "lm-url": srv.LMServer.URL,
		},
		JSON: true, Printer: printer,
	})
	if len(eagleOut.Errors) != 1 || eagleOut.Errors[0].Code != codeUnreachable {
		t.Fatalf("expected EAGLE_UNREACHABLE on scan --timeout, got %+v", eagleOut.Errors)
	}

	// R2: --timeout expiring during LM Studio model check maps to EAGLE_LM_UNREACHABLE.
	srv.ClearFaults()
	srv.HangLMModels = 2 * time.Second
	lmOut := handleDescribe(t.Context(), provider.Call{
		Path: "eagle describe",
		Flags: map[string]string{
			"folder": "Deadlines", "tag": "ai-described", "model": "qwen/qwen4-35b-a3b",
			"timeout": "120ms", "retries": "2",
			"eagle-url": srv.EagleServer.URL, "lm-url": srv.LMServer.URL,
		},
		JSON: true, Printer: printer,
	})
	if len(lmOut.Errors) != 1 || lmOut.Errors[0].Code != codeLMUnreachable {
		t.Fatalf("expected EAGLE_LM_UNREACHABLE on model scan --timeout, got %+v", lmOut.Errors)
	}

	// R3: --timeout expiring mid-batch in human mode reports deadline, not service failures.
	srv.ClearFaults()
	srv.HangItem["call:1"] = 2 * time.Second
	var stdout, stderr bytes.Buffer
	midOut := handleDescribe(t.Context(), provider.Call{
		Path: "eagle describe",
		Flags: map[string]string{
			"folder": "Deadlines", "tag": "ai-described", "model": "qwen/qwen4-35b-a3b",
			"timeout": "180ms", "retries": "0",
			"eagle-url": srv.EagleServer.URL, "lm-url": srv.LMServer.URL,
		},
		Stdout: &stdout, Stderr: &stderr, Printer: printer,
	})
	if len(midOut.Errors) != 1 || midOut.Errors[0].Code != codePartialFailure {
		t.Fatalf("expected EAGLE_PARTIAL_FAILURE on mid-batch --timeout, got %+v", midOut.Errors)
	}
	if !strings.Contains(stdout.String(), "--timeout expired") || strings.Contains(stdout.String(), "service failures") {
		t.Fatalf("wrong human stop reason on --timeout: %q", stdout.String())
	}
}
