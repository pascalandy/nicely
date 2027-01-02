package normalize

import (
	"bytes"
	"context"
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

func makeWAV(chunks ...struct {
	id   string
	size uint32
	data []byte
},
) []byte {
	var body bytes.Buffer
	body.WriteString("WAVE")
	for _, ch := range chunks {
		body.WriteString(ch.id)
		_ = binary.Write(&body, binary.LittleEndian, ch.size)
		body.Write(ch.data)
	}
	var out bytes.Buffer
	out.WriteString("RIFF")
	_ = binary.Write(&out, binary.LittleEndian, uint32(body.Len()))
	out.Write(body.Bytes())
	return out.Bytes()
}

func TestWAVSubchunks(t *testing.T) {
	type chunk = struct {
		id   string
		size uint32
		data []byte
	}
	fmtChunk := chunk{"fmt ", 16, make([]byte, 16)}
	dataChunk := chunk{"data", 4, []byte{1, 2, 3, 4}}
	valid := makeWAV(fmtChunk, dataChunk)
	oddPadded := makeWAV(fmtChunk, chunk{"JUNK", 3, []byte{0, 0, 0, 0}}, dataChunk)
	inflated := makeWAV(fmtChunk, chunk{"data", 1000, []byte{1, 2, 3, 4}})
	trailing := append(append([]byte{}, valid...), 0xde, 0xad)
	noData := makeWAV(fmtChunk)
	truncated := valid[:len(valid)-2]
	avi := append([]byte("RIFF\x0c\x00\x00\x00AVI "), make([]byte, 8)...)

	for _, tc := range []struct {
		name string
		raw  []byte
		ok   bool
	}{
		{"valid", valid, true},
		{"odd_padded", oddPadded, true},
		{"non_wave_riff", avi, true},
		{"truncated", truncated, false},
		{"inflated_data", inflated, false},
		{"trailing_garbage", trailing, false},
		{"missing_data", noData, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d, c := fixture(t)
			in := filepath.Join(d, "in.wav")
			if err := os.WriteFile(in, tc.raw, 0o600); err != nil {
				t.Fatal(err)
			}
			c.Args = []string{in, filepath.Join(d, "out.wav")}
			fake(t, success)
			c.Flags["dry-run"] = "true"
			dry := handle(context.Background(), c)
			if tc.ok && len(dry.Errors) != 0 || !tc.ok && (len(dry.Errors) != 1 || dry.Errors[0].Code != contract.UsageInvalid) {
				t.Fatalf("unexpected dry-run result: %+v", dry)
			}
			if _, err := os.Stat(c.Args[1]); !os.IsNotExist(err) {
				t.Fatalf("dry run created output: %v", err)
			}
			delete(c.Flags, "dry-run")
			out := handle(context.Background(), c)
			if tc.ok {
				if len(out.Errors) != 0 {
					t.Fatalf("expected success, got %+v", out.Errors)
				}
			} else {
				if len(out.Errors) != 1 || out.Errors[0].Code != contract.UsageInvalid {
					t.Fatalf("expected USAGE_INVALID, got %+v", out)
				}
				if _, err := os.Stat(c.Args[1]); !os.IsNotExist(err) {
					t.Fatalf("unexpected output created: %v", err)
				}
			}
		})
	}
}

func TestStderrErrorMap(t *testing.T) {
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name     string
		stderr   string
		wantCode contract.Code
		wantExit contract.ExitCode
	}{
		{"corrupt", "ERROR:   - Invalid or corrupted media file: bad.wav", contract.UsageInvalid, contract.ExitUsage},
		{"no_audio_file", "ERROR:   - File does not contain any audio streams: noaudio.mp4", contract.UsageInvalid, contract.ExitUsage},
		{"no_audio_generic", "ERROR: input does not contain any audio streams", contract.UsageInvalid, contract.ExitUsage},
		{"unmatched", "ERROR: unexpected encoder crash", contract.Runtime, contract.ExitRuntime},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, c := fixture(t)
			fake(t, "echo '"+tc.stderr+"' >&2; exit 1")
			out := handle(context.Background(), c)
			v := m.Registry().Decide(out)
			if v.Lead != tc.wantCode || v.Exit != tc.wantExit {
				t.Fatalf("got %+v, want code=%s exit=%d", v, tc.wantCode, tc.wantExit)
			}
		})
	}
}

func TestDryRunPendingChecks(t *testing.T) {
	for _, overwrite := range []bool{false, true} {
		name := "create"
		wantFirst := "publication.link"
		if overwrite {
			name = "overwrite"
			wantFirst = "publication.rename"
		}
		t.Run(name, func(t *testing.T) {
			_, c := fixture(t)
			c.JSON = true
			c.Flags["dry-run"] = "true"
			if overwrite {
				if err := os.WriteFile(c.Args[1], []byte("existing"), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			fake(t, "exit 99")
			out := handle(context.Background(), c)
			if len(out.Errors) != 0 {
				t.Fatalf("%+v", out.Errors)
			}
			data := out.Data.(map[string]any)
			checks, ok := data["pending_checks"].([]provider.PendingCheck)
			if !ok || len(checks) != 2 {
				t.Fatalf("expected 2 pending checks, got %#v", data["pending_checks"])
			}
			if checks[0].ID != wantFirst || checks[1].ID != "media.validate" || checks[1].Message == "" {
				t.Fatalf("unexpected pending checks: %+v", checks)
			}
		})
	}
}

func TestEnvSanitization(t *testing.T) {
	badTmp := t.TempDir()
	d, c := fixture(t)
	bin := t.TempDir()
	t.Chdir(d)

	t.Setenv("FFREPORT", "file=leaked.log")
	t.Setenv("FORCE_COLOR", "1")
	t.Setenv("CLICOLOR_FORCE", "1")
	t.Setenv("AV_LOG_FORCE_COLOR", "1")
	t.Setenv("NO_COLOR", "0")
	t.Setenv("TMP", badTmp)
	t.Setenv("TEMP", badTmp)
	t.Setenv("TMPDIR", badTmp)

	checkEnv := `
for v in FFREPORT FORCE_COLOR CLICOLOR_FORCE AV_LOG_FORCE_COLOR; do
  eval "val=\${$v+set}"
  if [ -n "$val" ]; then echo "LEAKED $v" >&2; exit 42; fi
done
if [ "$NO_COLOR" != "1" ] || [ "$LC_ALL" != "C" ] || [ "$FFMPEG_PATH" != "ffmpeg" ]; then
  echo "BAD_BASE_ENV" >&2; exit 43
fi
`
	for name, probe := range map[string]string{"ffmpeg": "ffmpeg version n9.1", "ffmpeg-normalize": "ffmpeg-normalize v1.47.2"} {
		script := "#!/bin/sh\n" + checkEnv + `case $1 in -version|--version) echo '` + probe + `'; exit 0;; esac
if [ "$TMP" != "$HOME" ] || [ "$TEMP" != "$HOME" ] || [ "$TMPDIR" != "$HOME" ] || [ "$XDG_CONFIG_HOME" != "$HOME" ] || [ "$HOME" = "" ] || [ "$TMPDIR" = "` + badTmp + `" ]; then
  echo "BAD_TMP_ENV" >&2; exit 44
fi
` + success + "\n"
		if err := os.WriteFile(filepath.Join(bin, name), []byte(script), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin)

	// Verify both dry-run (Check) and full execution (Exec).
	c.Flags["dry-run"] = "true"
	if out := handle(context.Background(), c); len(out.Errors) != 0 {
		t.Fatalf("dry-run env check failed: %+v", out.Errors)
	}
	delete(c.Flags, "dry-run")
	if out := handle(context.Background(), c); len(out.Errors) != 0 {
		t.Fatalf("exec env check failed: %+v", out.Errors)
	}
	if _, err := os.Stat(filepath.Join(d, "leaked.log")); !os.IsNotExist(err) {
		t.Fatalf("leaked.log should not exist")
	}
}

func TestExtraRowsRejected(t *testing.T) {
	_, c := fixture(t)
	const row = `{"status":"normalized","input_file":"test"}`
	fake(t, strings.Replace(success, row, row+","+row, 1))
	out := handle(context.Background(), c)
	if len(out.Errors) != 1 || out.Errors[0].Code != contract.Runtime {
		t.Fatalf("expected RUNTIME for extra rows, got %+v", out)
	}
	if _, err := os.Stat(c.Args[1]); !os.IsNotExist(err) {
		t.Fatalf("unexpected output created: %v", err)
	}
}

func TestPlanStdoutAndJSON(t *testing.T) {
	for _, jsonMode := range []bool{false, true} {
		name := "text"
		if jsonMode {
			name = "json"
		}
		t.Run(name, func(t *testing.T) {
			_, c := fixture(t)
			c.Path = "ffmpegnormalize plan"
			c.JSON = jsonMode
			var stdout bytes.Buffer
			c.Stdout = &stdout
			fake(t, `echo 'WARNING: Dry run used, not actually running second-pass command' >&2`)
			out := handle(context.Background(), c)
			if len(out.Errors) != 0 {
				t.Fatalf("%+v", out.Errors)
			}
			if jsonMode {
				if stdout.Len() != 0 {
					t.Fatalf("expected empty stdout in JSON mode, got %q", stdout.String())
				}
			} else {
				want := "Planned output " + provider.Display(c.Args[1]) + "\n"
				if stdout.String() != want {
					t.Fatalf("got stdout %q, want %q", stdout.String(), want)
				}
			}
			data := out.Data.(map[string]any)
			if data["mode"] != "plan" || data["tracks"] != 1 || data["setting"] != "-23" || data["output"] != c.Args[1] {
				t.Fatalf("unexpected plan data: %+v", data)
			}
		})
	}
}

func TestReplayGainStreams(t *testing.T) {
	const first = `{"status":"normalized","input_file":"copy","stream_id":1,"ebu_pass2":{"input_i":-24,"input_tp":-20}}`
	for _, tc := range []struct {
		name, second string
		valid        bool
	}{
		{"distinct", `{"status":"normalized","input_file":"copy","stream_id":3}`, true},
		{"duplicate", first, false},
		{"missing", `{"status":"normalized","input_file":"copy"}`, false},
		{"other_file", `{"status":"normalized","input_file":"other","stream_id":3}`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d, c := fixture(t)
			c.Path = "ffmpegnormalize replaygain"
			c.Args = []string{d + "/in.mp4", d + "/out.mp4"}
			if err := os.WriteFile(c.Args[0], []byte("original"), 0o600); err != nil {
				t.Fatal(err)
			}
			fake(t, `case "$0" in
 *ffmpeg-normalize) echo '[`+first+","+tc.second+`]' ;;
 *) case "$*" in
 *ffmetadata*) echo 'REPLAYGAIN_TRACK_GAIN=1.00 dB
REPLAYGAIN_TRACK_PEAK=0.100000' ;;
 *) echo SHA256=`+strings.Repeat("a", 64)+` ;;
 esac ;;
 esac`)
			out := handle(context.Background(), c)
			got, err := os.ReadFile(c.Args[1])
			if tc.valid {
				if len(out.Errors) != 0 || err != nil || string(got) != "original" {
					t.Fatal(out, err)
				}
			} else if len(out.Errors) != 1 || out.Errors[0].Code != contract.Runtime || !os.IsNotExist(err) {
				t.Fatal(out, err)
			}
		})
	}
}
