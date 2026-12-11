package autoeditor

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/providers/autoeditor/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

func TestProviderContractCheck(t *testing.T) {
	if err := provider.Check(Provider); err != nil {
		t.Fatalf("provider.Check failed: %v", err)
	}
}

func TestDryRunPlansAndPrereqs(t *testing.T) {
	f := defaultStubs(t)

	for _, tc := range []struct {
		name        string
		sub         string
		args        []string
		flags       map[string]string
		wantConfirm bool
	}{
		{"cache-clear", "cache clear", nil, nil, true},
		{"cache-clear-force", "cache clear", nil, map[string]string{"force": "true"}, false},
		{"whisper-write", "whisper write", []string{f.input, f.model, filepath.Join(f.dir, "out.srt")}, nil, false},
		{"edit-default-out", "edit", []string{f.input}, nil, false},
		{"edit-explicit-out", "edit", []string{f.input}, map[string]string{"output": f.out}, false},
		{"export-default-out", "export", []string{f.input}, map[string]string{"format": "premiere"}, false},
		{"export-explicit-out", "export", []string{f.input}, map[string]string{"format": "v3", "output": filepath.Join(f.dir, "out.v3")}, false},
		{"clip-sequence", "clip-sequence", []string{f.input}, map[string]string{"output": filepath.Join(f.dir, "parts.mp4")}, false},
		{"edit-url", "edit-url", []string{"https://example.com/v"}, map[string]string{"output": f.out}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			call := testCall(t, tc.sub, tc.args...)
			call.Flags["dry-run"] = "true"
			for k, v := range tc.flags {
				call.Flags[k] = v
			}
			plan := assertDryRunPlan(t, runTestCall(t, call), tc.wantConfirm)
			if tc.name == "edit-default-out" && plan["output"] != filepath.Join(f.dir, "clip_ALTERED.mp4") {
				t.Fatalf("default output = %v", plan["output"])
			}
			if tc.name == "export-default-out" && plan["output"] != filepath.Join(f.dir, "clip_ALTERED.xml") {
				t.Fatalf("default export output = %v", plan["output"])
			}
			if _, err := os.Stat(f.out); !os.IsNotExist(err) {
				t.Fatalf("dry-run created output: %v", err)
			}
		})
	}

	t.Run("missing-auto-editor-in-dry-run", func(t *testing.T) {
		t.Setenv("PATH", t.TempDir())
		call := testCall(t, "edit", f.input)
		call.Flags["dry-run"] = "true"
		call.Flags["output"] = f.out
		assertCore(t, runTestCall(t, call), contract.PrereqMissing, 78)
	})

	t.Run("missing-yt-dlp-in-edit-url-dry-run", func(t *testing.T) {
		ae := "#!/bin/sh\nif [ \"$1\" = \"--version\" ]; then echo '31.12.0'; exit 0; fi\nexit 0\n"
		stubPrograms(t, ae, "")
		call := testCall(t, "edit-url", "https://example.com/v")
		call.Flags["dry-run"] = "true"
		call.Flags["output"] = f.out
		assertCore(t, runTestCall(t, call), contract.PrereqMissing, 78)

		call.Flags["yt-dlp-location"] = f.ytdlp
		assertDryRunPlan(t, runTestCall(t, call), false)
	})
}

func TestConfirmationAndErrorCatalogOffline(t *testing.T) {
	f := defaultStubs(t)
	writeSample(t, f.out)

	t.Run("confirm-cache-clear", func(t *testing.T) {
		assertCore(t, runTestCall(t, testCall(t, "cache clear")), contract.ConfirmationRequired, 2)
	})
	t.Run("confirm-overwrite-edit", func(t *testing.T) {
		call := testCall(t, "edit", f.input)
		call.Flags["output"] = f.out
		assertCore(t, runTestCall(t, call), contract.ConfirmationRequired, 2)
	})
	t.Run("confirm-overwrite-export", func(t *testing.T) {
		expOut := filepath.Join(f.dir, "existing.xml")
		writeSample(t, expOut)
		call := testCall(t, "export", f.input)
		call.Flags["format"] = "premiere"
		call.Flags["output"] = expOut
		assertCore(t, runTestCall(t, call), contract.ConfirmationRequired, 2)
	})
	t.Run("confirm-overwrite-clip-sequence", func(t *testing.T) {
		writeSample(t, filepath.Join(f.dir, "parts-0.mp4"))
		call := testCall(t, "clip-sequence", f.input)
		call.Flags["output"] = filepath.Join(f.dir, "parts.mp4")
		assertCore(t, runTestCall(t, call), contract.ConfirmationRequired, 2)
	})
	t.Run("confirm-overwrite-edit-url", func(t *testing.T) {
		call := testCall(t, "edit-url", "https://example.com/v")
		call.Flags["output"] = f.out
		assertCore(t, runTestCall(t, call), contract.ConfirmationRequired, 2)
	})
	t.Run("confirm-overwrite-sidecar", func(t *testing.T) {
		writeSample(t, f.sidecar)
		fresh := filepath.Join(f.dir, "fresh.mp4")
		writeSample(t, filepath.Join(f.dir, "fresh.srt"))
		call := testCall(t, "edit", f.input)
		call.Flags["output"] = fresh
		assertCore(t, runTestCall(t, call), contract.ConfirmationRequired, 2)
	})
	t.Run("confirm-interactive-decline", func(t *testing.T) {
		call := testCall(t, "cache clear")
		call.Mode = contract.Interactive
		call.Stdin = strings.NewReader("n\n")
		assertCore(t, runTestCall(t, call), contract.ConfirmationRequired, 2)
	})

	for _, tc := range []struct {
		name   string
		stderr string
		code   contract.Code
		exit   int
	}{
		{"invalid-media", "Error! Invalid media data: clip.mp4", client.CodeInvalidMedia, 2},
		{"empty-timeline", "Error! Timeline is empty, nothing to do.", client.CodeEmptyTimeline, 1},
		{"whisper-model", "Error! Could not load whisper model: bad", client.CodeWhisperModelFailed, 2},
		{"download-failed", "Error! Download file wasn't created: dl", client.CodeDownloadFailed, 1},
		{"auth-rejected", "Error! License key is in a bad format.", contract.AuthRejected, 78},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := "#!/bin/sh\nif [ \"$1\" = \"--version\" ]; then echo '31.12.0'; exit 0; fi\necho \"" + tc.stderr + "\" >&2\nexit 1\n"
			stubPrograms(t, body, "")
			call := testCall(t, "preview", f.input)
			got := runTestCall(t, call)
			assertCore(t, got, tc.code, tc.exit)
			if len(got.Errors) != 1 || got.Errors[0].Message == "" || got.Errors[0].Hint == "" {
				t.Fatalf("expected catalog message and hint: %#v", got.Errors)
			}
		})
	}

	t.Run("warning-passthrough", func(t *testing.T) {
		body := "#!/bin/sh\nif [ \"$1\" = \"--version\" ]; then echo '31.12.0'; exit 0; fi\necho 'Warning! Scaled to 1080p.' >&2\nprintf 'length:\\n - input: 0:00:04.00 (120) 100%%\\n - output: 0:00:02.00 (60) 50%%\\n - diff: -0:00:02.00 (-60) -50%%\\nclips:\\n - amount: 1\\n - smallest: 0:00:02.00 (60)\\n - largest: 0:00:02.00 (60)\\ncuts:\\n - amount: 1\\n - smallest: 0:00:02.00 (60)\\n - largest: 0:00:02.00 (60)\\n'\n"
		stubPrograms(t, body, "")
		got := runTestCall(t, testCall(t, "preview", f.input))
		assertCore(t, got, "", 0)
		if len(got.Warnings) != 1 || got.Warnings[0].Code != client.WarnAutoEditorWarnings {
			t.Fatalf("warnings = %#v", got.Warnings)
		}
	})
}
