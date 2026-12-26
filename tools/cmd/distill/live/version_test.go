package live

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/pascalandy/nicely/tools/cmd/distill/testutil"

	"github.com/pascalandy/nicely/tools/cmd/distill/workspace"
)

func TestVersionProbe(t *testing.T) {
	for manifest, want := range map[string]string{
		"[programs.flac]\nversion = '1'":                       "--version",
		"[programs.flac]\nprobe = ['-V']":                      "-V",
		"[programs.flac]\nprobe = ['version']":                 "version",
		"[programs.flac]\nprobe = ['-ver']":                    "-ver",
		"[programs.flac]\nprobe = ['-ver', '-o', 'x']":         "",
		"[programs.flac]\nprobe = ['-version2']":               "",
		"[programs.other]\nversion = '1'":                      "",
		"[programs.flac]\nprobe = []":                          "",
		"[programs.flac]\nprobe = ['-c', 'echo 1.5.0']":        "",
		"[programs.flac]\nprobe = ['--version', '--output=x']": "",
		"[programs.flac]\nprobe = ['--help']":                  "",
		"programs = 1":                                         "",
	} {
		got, err := probeOf([]byte(manifest), "flac")
		if got != want || (err == nil) != (want != "") {
			t.Errorf("%q: got %q, %v", manifest, got, err)
		}
	}
	// 7z refuses the shared probes, so only 7z may use the command i, alone.
	for probe, want := range map[string]string{"['i']": "i", "['-V']": "-V", "['']": "", "['i', 'x']": "", "['l']": ""} {
		if got, err := probeOf([]byte("[programs.7z]\nprobe = "+probe), "7z"); got != want || (err == nil) != (want != "") {
			t.Errorf("7z %s: got %q, %v", probe, got, err)
		}
	}
	for _, probe := range []string{"i", ""} {
		if got, err := probeOf([]byte("[programs.flac]\nprobe = ['"+probe+"']"), "flac"); err == nil {
			t.Errorf("flac accepted the probe %q as %q", probe, got)
		}
	}
	for text, want := range map[string]string{
		"qpdf version 12.4.2\nRun qpdf --copyright": "12.4.2",
		"flac 1.5.0": "1.5.0",
		"LAME 64bits version 4.0 (https://lame.sourceforge.io)": "4.0",
		"speexenc (Speex encoder) version 1.2.1 (compiled Oct)": "1.2.1",
		"tool (1.2.3)":                                          "1.2.3",
		"tool version 12.4.2-rc1":                               "12.4.2-rc1",
		"ffmpeg version 6.1.1-3ubuntu5 Copyright":               "6.1.1-3ubuntu5",
		"*** Zstandard CLI (64-bit) v1.6.0, by Yann Collet ***": "1.6.0",
		"tool V2.4.1":                                           "2.4.1",
		"tool 7 from 2026":                                      "",
		"release 3. next":                                       "",
		"jq-1.8.2":                                              "1.8.2",
		"potrace 1.16. Copyright (C) 2001-2019":                 "1.16",
		"tool (1.16).":                                          "1.16",
		"tool 1.16..":                                           "1.16.",
		"tool 1.16.,":                                           "1.16.",
		"tool (1.16.)":                                          "1.16.",
		"tool .1.16.":                                           "",
		"tool 1.2.3-rc1.":                                       "1.2.3-rc1",
		"tool 1.2.x.":                                           "1.2.x",
		"jq-1.8.2-rc1":                                          "1.8.2-rc1",
		"libjq-1.8.2":                                           "",
		"other-1.8.2":                                           "",
		"Ispell Version 3.2.06 (but really JQ 1.7.6)":           "1.7.6",
		"Ispell 3.2.06 (but really jq version 1.7.6-rc1)":       "1.7.6-rc1",
		"Ispell 3.2.06 (but really other 1.7.6)":                "3.2.06",
		"jq version 1.8.2\nCopyright 2026 jq.\n2.1 is a format": "1.8.2",
	} {
		if got := versionIn(text, "jq"); got != want {
			t.Errorf("%q: got %q, want %q", text, got, want)
		}
	}
}

func TestCheckVersion(t *testing.T) {
	needSandbox(t)
	stage := t.TempDir()
	put(t, filepath.Join(stage, "providers/mytool/manifest.toml"), "[programs.tool]\nversion = '1'\n")
	b := Binding{Tool: "mytool", Executable: "tool", Version: "1.2.3"}
	for name, script := range map[string]string{
		"same":       "echo 'tool 1.2.3'",
		"stderr":     "echo 'tool 1.2.3' >&2",
		"named":      "echo 'tool-1.2.3'",
		"sentence":   "echo 'tool 1.2.3.'",
		"ispell":     "echo '@(#) International Ispell Version 3.2.06 (but really Tool 1.2.3)'",
		"ispell-rc":  "echo '@(#) International Ispell Version 1.2.3 (but really Tool 1.2.3-rc1)'",
		"two-dots":   "echo 'tool 1.2.3..'",
		"rc-dot":     "echo 'tool 1.2.3-rc1.'",
		"named-rc":   "echo 'tool-1.2.3-rc1'",
		"provider":   "echo 'mytool-1.2.3'",
		"older":      "echo 'tool 1.2'",
		"prerelease": "echo 'tool 1.2.3-rc1'",
		"failed":     "echo 'tool 1.2.3'; exit 3",
		"silent":     "true",
		"left-file":  "echo 'tool 1.2.3'; : > left",
		"other-arg":  "[ \"$1\" = --version ] || echo 'tool 1.2.3'",
	} {
		w, err := workspace.Create(testutil.TempDir(t), "first")
		must(t, err)
		program := filepath.Join(stage, name)
		put(t, program, "#!/bin/sh\n"+script+"\n")
		must(t, os.Chmod(program, 0o700))
		err = checkVersion(t.Context(), w, b, stage, program)
		if accepted := slices.Contains([]string{"same", "stderr", "named", "sentence", "ispell"}, name); (err == nil) != accepted {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// A probe can call the system programs. It reaches no network, no file of the caller and no folder but the target.
func TestProbeSandbox(t *testing.T) {
	needSandbox(t)
	stage, other := t.TempDir(), testutil.TempDir(t)
	put(t, filepath.Join(stage, "providers/mytool/manifest.toml"), "[programs.tool]\nversion = '1'\n")
	put(t, filepath.Join(other, "private"), "text")
	b := Binding{Tool: "mytool", Executable: "tool", Version: "1.2.3"}
	for name, script := range map[string]string{
		"sys":     "[ ! -e /sys ] && echo 'tool 1.2.3'",
		"helper":  "echo 'tool x.2.3' | sed s/x/1/",
		"path":    "[ \"$PATH\" = /usr/bin ] && echo 'tool 1.2.3'",
		"network": "[ $(grep -c : /proc/net/dev) = 1 ] && echo 'tool 1.2.3'",
		"private": "[ ! -e '" + other + "/private' ] && echo 'tool 1.2.3'",
		"home":    ": > \"$HOME/left\" && : > /tmp/left && echo 'tool 1.2.3'",
		"outside": "{ echo x > '" + other + "/left'; } 2>/dev/null || echo 'tool 1.2.3'",
		"system":  "{ echo x > /usr/bin/left; } 2>/dev/null || echo 'tool 1.2.3'",
		"itself":  "{ echo x > \"$0\"; } 2>/dev/null || echo 'tool 1.2.3'",
	} {
		w, err := workspace.Create(testutil.TempDir(t), "first")
		must(t, err)
		program := filepath.Join(stage, name)
		put(t, program, "#!/bin/sh\n"+script+"\n")
		must(t, os.Chmod(program, 0o700))
		if err := checkVersion(t.Context(), w, b, stage, program); err != nil {
			t.Errorf("%s: %v", name, err)
		}
		for _, path := range []string{filepath.Join(w.Dir(), "home/left"), filepath.Join(other, "left")} {
			if _, err := os.Lstat(path); !os.IsNotExist(err) {
				t.Errorf("%s: the probe wrote %s", name, path)
			}
		}
	}
}

// exiftool prints its version for -ver alone. The probe must leave the target empty, as for the others.
func TestVerProbe(t *testing.T) {
	needSandbox(t)
	stage := t.TempDir()
	put(t, filepath.Join(stage, "providers/exiftool/manifest.toml"), "[programs.exiftool]\nprobe = ['-ver']\n")
	b := Binding{Tool: "exiftool", Executable: "exiftool", Version: "13.68"}
	for name, script := range map[string]string{
		"exiftool":  "[ \"$*\" = -ver ] && echo 13.68",
		"left-file": "echo 13.68; : > left",
		"older":     "echo 13.67",
	} {
		w, err := workspace.Create(testutil.TempDir(t), "first")
		must(t, err)
		program := filepath.Join(stage, name)
		put(t, program, "#!/bin/sh\n"+script+"\n")
		must(t, os.Chmod(program, 0o700))
		if err := checkVersion(t.Context(), w, b, stage, program); (err == nil) != (name == "exiftool") {
			t.Errorf("%s: %v", name, err)
		}
	}
}
