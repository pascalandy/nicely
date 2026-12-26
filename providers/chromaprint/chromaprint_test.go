package chromaprint

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/providers/chromaprint/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

func TestProvider(t *testing.T) {
	if err := provider.Check(Provider); err != nil {
		t.Fatal(err)
	}
}

func TestFingerprint(t *testing.T) {
	// 7.5 seconds of audio give 39 items.
	part := base64.RawURLEncoding.EncodeToString([]byte{1, 0, 0, 39, 1})
	log := fake(t, `case "$all" in *"-length 7.5"*) echo '{"duration": 20.00, "fingerprint": "`+part+`"}'; exit 0;; esac`)
	dir := t.TempDir()
	a, b := writeFile(t, filepath.Join(dir, "a.mp3"), "x"), writeFile(t, filepath.Join(dir, "b.mp3"), "y")
	for name, tc := range map[string]struct {
		flags      flags
		args, text string
		data       fields
	}{
		"default":   {nil, "-json -length 120 -algorithm 2", text(2) + "\n", fields{"count": 2, "total_items": 280, "algorithm": 2, "damaged_count": 0}},
		"algorithm": {flags{"algorithm": "5"}, "-json -length 120 -algorithm 5", text(5) + "\n", fields{"total_items": 280, "algorithm": 5}},
		"length":    {flags{"length": "7.5"}, "-json -length 7.5 -algorithm 2", "Only the first 7.5 s were read\n", nil},
		"raw":       {flags{"raw": "true"}, "-json -length 120 -algorithm 2 -raw", "4294967295,7\n", fields{"total_items": 4, "lowest_value": int64(7), "highest_value": int64(4294967295)}},
		"signed":    {flags{"raw": "true", "signed": "true"}, "-json -length 120 -algorithm 2 -raw -signed", "-5,7\n", fields{"lowest_value": int64(-5), "highest_value": int64(7)}},
		"samples":   {flags{"format": "s16le", "rate": "8000", "channels": "2"}, "-json -length 120 -algorithm 2 -format s16le -rate 8000 -channels 2", text(2), nil},
		"damaged":   {flags{"allow-damaged": "true"}, "-json -length 120 -algorithm 2 -ignore-errors", text(2), nil},
	} {
		t.Run(name, func(t *testing.T) {
			out, v, stdout := run(t, newCall(t, "fingerprint", tc.flags, a, b))
			data, _ := out.Data.(fields)
			if v.Exit != 0 || len(out.Results) != 2 || !strings.Contains(stdout, tc.text) {
				t.Fatalf("%+v %v %q", v, out, stdout)
			}
			for key, want := range tc.data {
				if data[key] != want {
					t.Errorf("%s: %v, not %v", key, data[key], want)
				}
			}
			calls, err := os.ReadFile(log)
			if err != nil || !strings.HasSuffix(string(calls), "\n"+tc.args+" "+b+"\n") {
				t.Errorf("%s %v", calls, err)
			}
		})
	}
}

func TestChunks(t *testing.T) {
	fake(t, "")
	input := writeFile(t, filepath.Join(t.TempDir(), "a.mp3"), "x")
	for name, f := range map[string]flags{
		"plain":   {"chunk": "15"},
		"overlap": {"chunk": "15", "overlap": "true", "length": "0", "algorithm": "5"},
		"clock":   {"chunk": "15", "clock": "true"},
	} {
		t.Run(name, func(t *testing.T) {
			out, v, stdout := run(t, newCall(t, "chunks", f, input))
			data, _ := out.Data.(fields)
			if v.Exit != 0 || data["count"] != 2 || data["covered_seconds"] != 20.0 || data["total_items"] != 280 || data["longest_chunk_seconds"] != 15.0 {
				t.Fatalf("%+v %v", v, data)
			}
			part := data["chunks"].([]fields)[1]
			if _, timed := part["unix_time"]; part["start_seconds"] != 15.0 || timed != (name == "clock") {
				t.Errorf("%v", part)
			}
			if !strings.Contains(stdout, "From 15 s, for 5 s") {
				t.Errorf("%q", stdout)
			}
		})
	}
}

func TestLostEnd(t *testing.T) {
	fake(t, `case "$all" in *-chunk*) echo '{"timestamp": 0.00, "duration": 19.00, "fingerprint": "`+text(2)+`"}'; exit 0;; esac`)
	input := writeFile(t, filepath.Join(t.TempDir(), "a.mp3"), "x")
	out, v, stdout := run(t, newCall(t, "chunks", flags{"chunk": "19"}, input))
	if data, _ := out.Data.(fields); v.Exit != 0 || data["covered_seconds"] != 19.0 || !strings.Contains(stdout, "The audio after 19 s is too short") {
		t.Errorf("%+v %v %q", v, out, stdout)
	}
}

func TestPaths(t *testing.T) {
	fake(t, "")
	t.Chdir(t.TempDir())
	if err := os.MkdirAll("real/deep", 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("real/deep", "link"); err != nil {
		t.Fatal(err)
	}
	writeFile(t, "real/up.mp3", "x")
	for _, path := range []string{"-x.mp3", "concat:a.mp3", "a $(b);*.mp3", "link/../up.mp3"} {
		if !strings.HasPrefix(path, "link") {
			writeFile(t, path, "x")
		}
		if _, v, _ := run(t, newCall(t, "fingerprint", nil, path)); v.Exit != 0 {
			t.Errorf("%s: %+v", path, v)
		}
	}
	for _, path := range []string{"none/../a.mp3", "http://127.0.0.1/a.mp3", "-", "real", ""} {
		if _, v, _ := run(t, newCall(t, "fingerprint", nil, path)); v != refusal(contract.UsageInvalid) {
			t.Errorf("%s: %+v", path, v)
		}
	}
}

func TestShortest(t *testing.T) {
	fake(t, `case "$all" in *"-algorithm 5"*) ;; *) echo 'ERROR: Empty fingerprint' >&2; exit 2;; esac`)
	whole := writeFile(t, filepath.Join(t.TempDir(), "a.aac"), "\xff\xf1\x50\x80........")
	if out, v, _ := run(t, newCall(t, "fingerprint", flags{"algorithm": "5"}, whole)); v.Exit != 0 {
		t.Errorf("%+v %v", v, out)
	}
	// The program reads under three seconds, and says that the file holds 20.
	cut := writeFile(t, filepath.Join(t.TempDir(), "a.mp3"), "x")
	for _, verb := range []string{"fingerprint", "chunks"} {
		f := flags{"algorithm": "5", "chunk": "15"}
		if _, v, _ := run(t, newCall(t, verb, f, cut)); v != refusal(client.CodeDamaged) {
			t.Errorf("%s: %+v", verb, v)
		}
		f["allow-damaged"] = "true"
		out, v, _ := run(t, newCall(t, verb, f, cut))
		if data, _ := out.Data.(fields); v.Exit != 0 || data["damaged"] != true && data["damaged_count"] != 1 {
			t.Errorf("allowed %s: %+v %v", verb, v, data)
		}
	}
	if _, v, _ := run(t, newCall(t, "fingerprint", flags{"algorithm": "1"}, cut)); v != refusal(client.CodeTooShort) {
		t.Errorf("%+v", v)
	}
}

func TestBrokenWAV(t *testing.T) {
	log := fake(t, "")
	input := writeFile(t, filepath.Join(t.TempDir(), "a.wav"), "RIFF\x20\x00\x00\x00WAVEdata\x09\x00\x00\x0012345678")
	if _, v, _ := run(t, newCall(t, "fingerprint", nil, input)); v != refusal(client.CodeDamaged) {
		t.Errorf("%+v", v)
	}
	if _, err := os.Stat(log); err == nil {
		t.Error("fpcalc read a broken file")
	}
	out, v, _ := run(t, newCall(t, "fingerprint", flags{"allow-damaged": "true"}, input))
	if data, _ := out.Data.(fields); v.Exit != 0 || data["damaged_count"] != 1 {
		t.Errorf("%+v %v", v, data)
	}
	// Samples without a header can start with any bytes.
	if _, v, _ := run(t, newCall(t, "fingerprint", flags{"format": "u8"}, input)); v.Exit != 0 {
		t.Errorf("%+v", v)
	}
}

// TestGuessedLength gives the durations of the program that it takes from the first frames, or not at all.
func TestGuessedLength(t *testing.T) {
	const aac = "\xff\xf1\x50\x80........"
	for name, tc := range map[string]struct {
		data, stated, length string
		duration, analyzed   float64
		calls                int
	}{
		"aac":          {aac, "157.41", "120", 20, 20, 1},
		"longer aac":   {aac, "157.41", "7", 20, 7, 2},
		"no duration":  {"x", "0.00", "120", 20, 20, 2},
		"ogg chain":    {"OggS........", "9.00", "120", 20, 20, 2},
		"no duration0": {"x", "0.00", "0", 20, 20, 1},
	} {
		log := fake(t, `echo '{"duration": `+tc.stated+`, "fingerprint": "`+text(2)+`"}'; exit 0`)
		input := writeFile(t, filepath.Join(t.TempDir(), "a"), tc.data)
		call := newCall(t, "fingerprint", flags{"length": tc.length}, input)
		out := Provider.Handlers[call.Path](t.Context(), call)
		if len(out.Errors) > 0 {
			t.Fatalf("%s: %+v", name, out.Errors)
		}
		data, _ := out.Results[0].Data.(fields)
		calls, err := os.ReadFile(log)
		if err != nil || data["duration_seconds"] != tc.duration || data["analyzed_seconds"] != tc.analyzed || data["length_checked"] != false || data["damaged"] != false || strings.Count(string(calls), "\n") != tc.calls {
			t.Errorf("%s: %v %s", name, data, calls)
		}
	}
}
