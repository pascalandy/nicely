package autoeditor

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/pascalandy/nicely/providers/autoeditor/client"
	"github.com/pascalandy/nicely/sdk/contract"
)

func TestDryRunValidationParity(t *testing.T) {
	f := defaultStubs(t)
	realDir := filepath.Join(f.dir, "real", "sub")
	if err := os.MkdirAll(realDir, 0o700); err != nil {
		t.Fatal(err)
	}
	victim := filepath.Join(f.dir, "real", "victim.mp4")
	writeSample(t, victim)
	dirLink := filepath.Join(f.dir, "dir-link")
	if err := os.Symlink(realDir, dirLink); err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name  string
		sub   string
		args  []string
		flags map[string]string
		lists map[string][]string
		code  contract.Code
	}{
		{"bad-crf", "edit", []string{f.input}, map[string]string{"output": f.out, "crf": "99"}, nil, contract.UsageInvalid},
		{"bad-gop", "edit", []string{f.input}, map[string]string{"output": f.out, "gop": "-1"}, nil, contract.UsageInvalid},
		{"bad-scale", "edit", []string{f.input}, map[string]string{"output": f.out, "scale": "0"}, nil, contract.UsageInvalid},
		{"bad-fps", "edit", []string{f.input}, map[string]string{"output": f.out, "frame-rate": "0"}, nil, contract.UsageInvalid},
		{"bad-fps-inf", "edit", []string{f.input}, map[string]string{"output": f.out, "frame-rate": "inf/1"}, nil, contract.UsageInvalid},
		{"bad-fps-hex", "edit", []string{f.input}, map[string]string{"output": f.out, "frame-rate": "0x1p4"}, nil, contract.UsageInvalid},
		{"bad-fps-underscore", "edit", []string{f.input}, map[string]string{"output": f.out, "frame-rate": "1_0"}, nil, contract.UsageInvalid},
		{"bad-fps-frac-hex", "edit", []string{f.input}, map[string]string{"output": f.out, "frame-rate": "0x1p4/1"}, nil, contract.UsageInvalid},
		{"bad-fps-frac-underscore", "edit", []string{f.input}, map[string]string{"output": f.out, "frame-rate": "30/1_0"}, nil, contract.UsageInvalid},
		{"bad-levels-tb-hex", "levels", []string{f.input}, map[string]string{"timebase": "0x1p4"}, nil, contract.UsageInvalid},
		{"bad-levels-tb-underscore", "levels", []string{f.input}, map[string]string{"timebase": "1_0"}, nil, contract.UsageInvalid},
		{"bad-sample-rate-range", "edit", []string{f.input}, map[string]string{"output": f.out, "sample-rate": "44.1"}, nil, contract.UsageInvalid},
		{"bad-sample-rate-unit", "edit", []string{f.input}, map[string]string{"output": f.out, "sample-rate": "48k"}, nil, contract.UsageInvalid},
		{"bad-sample-rate-exp", "edit", []string{f.input}, map[string]string{"output": f.out, "sample-rate": "1e5"}, nil, contract.UsageInvalid},
		{"bad-res", "edit", []string{f.input}, map[string]string{"output": f.out, "resolution": "1920"}, nil, contract.UsageInvalid},
		{"bad-transition", "edit", []string{f.input}, map[string]string{"output": f.out, "transition": "dissolve"}, nil, contract.UsageInvalid},
		{"bad-cut-out", "edit", []string{f.input}, map[string]string{"output": f.out}, map[string][]string{"cut-out": {"onlyone"}}, contract.UsageInvalid},
		{"bad-set-action", "edit", []string{f.input}, map[string]string{"output": f.out}, map[string][]string{"set-action": {"nil,0"}}, contract.UsageInvalid},
		{"bad-marker-color", "edit", []string{f.input}, map[string]string{"output": f.out}, map[string][]string{"marker": {"1s,Intro,bogus"}}, contract.UsageInvalid},
		{"bad-edit-level", "edit", []string{f.input}, map[string]string{"output": f.out}, map[string][]string{"edit-level": {"1:audio"}}, contract.UsageInvalid},
		{"bad-when-level", "edit", []string{f.input}, map[string]string{"output": f.out}, map[string][]string{"when-level": {"2:--bad"}}, contract.UsageInvalid},
		{"bad-option-prefix", "edit", []string{f.input}, map[string]string{"output": f.out, "margin": "--foo"}, nil, contract.UsageInvalid},
		{"bad-anorm", "edit", []string{f.input}, map[string]string{"output": f.out, "audio-normalize": "rms"}, nil, contract.UsageInvalid},
		{"bad-progress", "edit", []string{f.input}, map[string]string{"output": f.out, "progress": "spinner"}, nil, contract.UsageInvalid},
		{"bad-edit-timeout", "edit", []string{f.input}, map[string]string{"output": f.out, "timeout": "-1s"}, nil, contract.UsageInvalid},
		{"bad-timeout-overflow", "edit", []string{f.input}, map[string]string{"output": f.out, "timeout": "1e10"}, nil, contract.UsageInvalid},
		{"conflict-faststart", "edit", []string{f.input}, map[string]string{"output": f.out, "faststart": "true", "no-faststart": "true"}, nil, contract.UsageInvalid},
		{"missing-ext", "edit", []string{f.input}, map[string]string{"output": filepath.Join(f.dir, "noext")}, nil, contract.UsageInvalid},
		{"export-ext-v3-in-edit", "edit", []string{f.input}, map[string]string{"output": filepath.Join(f.dir, "out.v3")}, nil, contract.UsageInvalid},
		{"export-ext-xml-in-edit", "edit", []string{f.input}, map[string]string{"output": filepath.Join(f.dir, "out.xml")}, nil, contract.UsageInvalid},
		{"missing-input", "edit", []string{filepath.Join(f.dir, "missing.mp4")}, map[string]string{"output": f.out}, nil, client.CodeFileNotFound},
		{"missing-font", "edit", []string{f.input}, map[string]string{"output": f.out, "font": filepath.Join(f.dir, "missing.ttf")}, nil, client.CodeFileNotFound},
		{"symlink-parent-alias", "edit", []string{victim}, map[string]string{"output": dirLink + "/../victim.mp4"}, nil, contract.UsageInvalid},
		{"nul-byte", "edit", []string{f.input}, map[string]string{"output": f.out, "edit": "audio\x00bad"}, nil, contract.UsageInvalid},
		{"bad-export-fmt", "export", []string{f.input}, map[string]string{"format": "avi", "output": filepath.Join(f.dir, "o.xml")}, nil, contract.UsageInvalid},
		{"bad-export-ext", "export", []string{f.input}, map[string]string{"format": "premiere", "output": filepath.Join(f.dir, "o.mp4")}, nil, contract.UsageInvalid},
		{"bad-export-attr", "export", []string{f.input}, map[string]string{"format": "premiere", "output": filepath.Join(f.dir, "o.xml")}, map[string][]string{"export-attr": {"noequals"}}, contract.UsageInvalid},
		{"bad-export-attr-comma", "export", []string{f.input}, map[string]string{"format": "premiere", "output": filepath.Join(f.dir, "o.xml")}, map[string][]string{"export-attr": {"name=A,B"}}, contract.UsageInvalid},
		{"bad-url-scheme", "edit-url", []string{"ftp://example.com/a.mp4"}, map[string]string{"output": f.out}, nil, contract.UsageInvalid},
		{"bad-url-template", "edit-url", []string{"https://example.com/a"}, map[string]string{"output": f.out, "output-format": "sub/dl.%(ext)s"}, nil, contract.UsageInvalid},
		{"bad-timeout", "edit-url", []string{"https://example.com/a"}, map[string]string{"output": f.out, "timeout": "-5s"}, nil, contract.UsageInvalid},
		{"bad-whisper-threads", "whisper write", []string{f.input, f.model, filepath.Join(f.dir, "o.txt")}, map[string]string{"threads": "0"}, nil, contract.UsageInvalid},
		{"bad-whisper-threshold", "whisper write", []string{f.input, f.model, filepath.Join(f.dir, "o.txt")}, map[string]string{"threshold": "1.5"}, nil, contract.UsageInvalid},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			call := testCall(t, tc.sub, tc.args...)
			if tc.sub != "levels" {
				call.Flags["dry-run"] = "true"
			}
			for k, v := range tc.flags {
				call.Flags[k] = v
			}
			for k, v := range tc.lists {
				call.Lists[k] = v
			}
			assertCore(t, runTestCall(t, call), tc.code, 2)
		})
	}

	for _, validFPS := range []string{"1e1", "+30", ".5", "30.", "30/1.5"} {
		t.Run("valid-fps-"+validFPS, func(t *testing.T) {
			call := testCall(t, "edit", f.input)
			call.Flags["dry-run"] = "true"
			call.Flags["output"] = f.out
			call.Flags["frame-rate"] = validFPS
			assertCore(t, runTestCall(t, call), "", 0)
		})
	}
}

func TestReadOnlyDirAndTimeoutOffline(t *testing.T) {
	f := defaultStubs(t)

	if os.Geteuid() != 0 {
		roDir := filepath.Join(f.dir, "readonly")
		if err := os.Mkdir(roDir, 0o500); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(roDir, 0o700) })
		call := testCall(t, "edit", f.input)
		call.Flags["dry-run"] = "true"
		call.Flags["output"] = filepath.Join(roDir, "out.mp4")
		got := runTestCall(t, call)
		assertCore(t, got, contract.UsageInvalid, 2)
		if len(got.Errors) != 1 || !bytes.Contains([]byte(got.Errors[0].Hint), []byte("write")) {
			t.Fatalf("expected writable-directory hint, got %#v", got.Errors)
		}
	}

	stubPrograms(t, "#!/bin/sh\nif [ \"$1\" = \"--version\" ]; then echo '31.12.0'; exit 0; fi\nwhile :; do :; done\n", "")
	call := testCall(t, "preview", f.input)
	call.Flags["timeout"] = "150ms"
	assertCore(t, runTestCall(t, call), contract.Runtime, 1)
}
