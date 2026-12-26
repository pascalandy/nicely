package chromaprint

import (
	"context"
	"encoding/base64"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/providers/chromaprint/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestUsage(t *testing.T) {
	log := fake(t, "")
	dir := t.TempDir()
	song := writeFile(t, filepath.Join(dir, "a.mp3"), "x")
	hints := newCall(t, "chunks", nil).Printer
	for name, tc := range map[string]struct {
		flags flags
		hint  string
	}{
		"negative length": {flags{"length": "-1"}, "length"},
		"length NaN":      {flags{"length": "NaN"}, "length"},
		"long":            {flags{"length": "1000001"}, "length"},
		"algorithm 0":     {flags{"algorithm": "0"}, "algorithm"},
		"algorithm 6":     {flags{"algorithm": "6"}, "algorithm"},
		"signed only":     {flags{"signed": "true"}, "signed"},
		"rate only":       {flags{"rate": "8000"}, "format"},
		"channels only":   {flags{"channels": "2"}, "format"},
		"other format":    {flags{"format": "mp3"}, "format"},
		"rate 0":          {flags{"format": "u8", "rate": "0"}, "rate"},
		"high rate":       {flags{"format": "u8", "rate": "768001"}, "rate"},
		"channels 0":      {flags{"format": "u8", "channels": "0"}, "channels"},
		"many channels":   {flags{"format": "u8", "channels": "17"}, "channels"},
		"chunk 0":         {flags{"chunk": "0"}, "chunk"},
		"negative chunk":  {flags{"chunk": "-1"}, "chunk"},
		"long chunk":      {flags{"chunk": "1000001"}, "chunk"},
		"chunk NaN":       {flags{"chunk": "NaN"}, "chunk"},
		"no chunk":        {flags{"chunk": "x"}, "chunk"},
	} {
		if _, given := tc.flags["chunk"]; !given {
			tc.flags["chunk"] = "5"
		}
		out, v, _ := run(t, newCall(t, "chunks", tc.flags, song))
		if v != refusal(contract.UsageInvalid) || out.Errors[0].Hint != hints.T("chromaprint.hint."+tc.hint, nil) {
			t.Errorf("%s: %+v %+v", name, v, out.Errors)
		}
	}
	for name, content := range map[string]string{"hls": "#EXTM3U\n", "concat": "\ufeffffconcat version 1.0\n", "dash": "<?xml version=\"1.0\"?>\n<MPD>"} {
		if _, v, _ := run(t, newCall(t, "fingerprint", nil, song, writeFile(t, filepath.Join(dir, name), content))); v != refusal(contract.UsageInvalid) {
			t.Errorf("%s: %+v", name, v)
		}
	}
	if _, err := os.Stat(log); err == nil {
		t.Error("fpcalc read a file before the end of the checks")
	}
}

func TestToolAnswers(t *testing.T) {
	short := base64.RawURLEncoding.EncodeToString([]byte{1, 0, 0, 65, 1})
	say := func(line string, exit int) string { return fmt.Sprintf("echo '%s' >&2; exit %d", line, exit) }
	give := func(line string) string { return fmt.Sprintf("echo '%s'; exit 0", line) }
	lost := give(`{"duration": 20.00, "fingerprint": "` + short + `"}`)
	noted := `echo 'ERROR: Error reading from the audio source (Invalid data)' >&2`
	for name, tc := range map[string]struct {
		script string
		flags  flags
		want   contract.Verdict
	}{
		"gone":            {say("ERROR: Could not open the input file (No such file or directory)", 2), nil, refusal(contract.UsageInvalid)},
		"closed":          {say("ERROR: Could not open the input file (Permission denied)", 2), nil, refusal(contract.UsageInvalid)},
		"no audio":        {say("ERROR: Could not open the input file (Invalid data found when processing input)", 2), nil, refusal(client.CodeUnreadable)},
		"no stream":       {say("ERROR: Could not find any audio stream in the file (Stream not found)", 2), nil, refusal(client.CodeUnreadable)},
		"no codec":        {say("ERROR: Could not open the codec (Invalid argument)", 2), nil, refusal(client.CodeUnreadable)},
		"no converter":    {say("ERROR: Could not create an audio converter instance (Invalid argument)", 2), nil, refusal(client.CodeUnreadable)},
		"empty":           {say("ERROR: Empty fingerprint", 2), nil, refusal(client.CodeTooShort)},
		"no data":         {say("ERROR: Not enough audio data", 2), nil, refusal(client.CodeTooShort)},
		"read error":      {say("ERROR: Error reading from the audio source (Invalid data)", 3), nil, refusal(client.CodeDamaged)},
		"decoding error":  {say("ERROR: Error decoding the audio source (Invalid data)", 3), nil, refusal(client.CodeDamaged)},
		"lost end":        {lost, nil, refusal(client.CodeDamaged)},
		"more than said":  {give(`{"duration": 9.00, "fingerprint": "` + text(2) + `"}`), flags{"stated": "true"}, refusal(client.CodeDamaged)},
		"allowed more":    {give(`{"duration": 9.00, "fingerprint": "` + text(2) + `"}`), flags{"stated": "true", "allow-damaged": "true"}, contract.Verdict{}},
		"allowed loss":    {lost, flags{"allow-damaged": "true"}, contract.Verdict{}},
		"allowed error":   {noted, flags{"allow-damaged": "true"}, contract.Verdict{}},
		"error, exit 0":   {noted, nil, refusal(client.CodeDamaged)},
		"unknown, exit 0": {"echo 'ERROR: odd' >&2", nil, failed},
		"allowed, exit 3": {say("ERROR: Error reading from the audio source (Invalid data)", 3), flags{"allow-damaged": "true"}, failed},
		"unknown error":   {say("ERROR: odd", 2), nil, failed},
		"unknown exit":    {say("ERROR: Empty fingerprint", 4), nil, failed},
		"no output":       {"exit 0", nil, failed},
		"cut output":      {give(`{"duration": 20.00, "finger`), nil, failed},
		"new key":         {give(`{"duration": 20.00, "x": 1, "fingerprint": "` + text(2) + `"}`), nil, failed},
		"no duration":     {give(`{"fingerprint": "` + text(2) + `"}`), nil, failed},
		"two answers":     {`echo '{"duration": 20.00, "fingerprint": "` + text(2) + `"}'`, nil, failed},
		"other algorithm": {give(`{"duration": 20.00, "fingerprint": "` + text(3) + `"}`), nil, failed},
		"no text":         {give(`{"duration": 20.00, "fingerprint": "*"}`), nil, failed},
		"large value":     {`case "$all" in *-raw*) ` + give(`{"duration": 20.00, "fingerprint": [4294967296]}`) + `;; esac`, flags{"raw": "true"}, failed},
		"unsigned":        {`case "$all" in *-raw*) ` + give(`{"duration": 20.00, "fingerprint": [4294967295]}`) + `;; esac`, flags{"raw": "true", "signed": "true"}, failed},
		"no values":       {`case "$all" in *-raw*) ` + give(`{"duration": 20.00, "fingerprint": []}`) + `;; esac`, flags{"raw": "true"}, failed},
	} {
		t.Run(name, func(t *testing.T) {
			fake(t, tc.script)
			content := "x"
			if tc.flags["stated"] == "true" {
				content = "FORM....AIFF"
				delete(tc.flags, "stated")
			}
			out, v, _ := run(t, newCall(t, "fingerprint", tc.flags, writeFile(t, filepath.Join(t.TempDir(), "a.mp3"), content)))
			if v != tc.want {
				t.Fatalf("%+v %v", v, out)
			}
			if data, _ := out.Data.(fields); v.Exit == 0 && data["damaged_count"] != 1 {
				t.Errorf("%v", data)
			}
		})
	}
	fake(t, `case "$all" in *-chunk*) `+give(`{"timestamp": 3.00, "duration": 5.00, "fingerprint": "`+text(2)+`"}`)+`;; esac`)
	if _, v, _ := run(t, newCall(t, "chunks", flags{"chunk": "5", "clock": "true"}, writeFile(t, filepath.Join(t.TempDir(), "a"), "x"))); v != failed {
		t.Errorf("clock: %+v", v)
	}
}

func TestMissingProgram(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	input := writeFile(t, filepath.Join(t.TempDir(), "a.mp3"), "x")
	want := contract.Verdict{Lead: contract.PrereqMissing, Exit: contract.ExitHuman}
	for _, verb := range []string{"fingerprint", "chunks"} {
		if _, v, _ := run(t, newCall(t, verb, flags{"chunk": "5"}, input)); v != want {
			t.Errorf("%s: %+v", verb, v)
		}
	}
}

func TestCancel(t *testing.T) {
	for _, tc := range []struct {
		signal os.Signal
		want   contract.Verdict
	}{
		{syscall.SIGINT, contract.Verdict{Lead: contract.Interrupted, Exit: contract.ExitInterrupted}},
		{syscall.SIGTERM, contract.Verdict{Lead: contract.Terminated, Exit: contract.ExitTerminated}},
	} {
		dir, marker := t.TempDir(), filepath.Join(t.TempDir(), "started")
		fake(t, `: > '`+marker+`'; exec /bin/sleep 60`)
		call := newCall(t, "fingerprint", nil, writeFile(t, filepath.Join(dir, "a.mp3"), "x"))
		providertest.Cancels(t, registry(t), providertest.CancelCase{Marker: marker, Signal: tc.signal, Want: tc.want, Paths: []string{dir}}, func(ctx context.Context) contract.Outcome {
			return fingerprint(ctx, call)
		})
	}
}
