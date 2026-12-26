package chromaprint

import (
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
	log := fake(t, "")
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
	input := writeFile(t, filepath.Join(t.TempDir(), "a.mp3"), "x")
	if out, v, _ := run(t, newCall(t, "fingerprint", flags{"algorithm": "5"}, input)); v.Exit != 0 {
		t.Errorf("%+v %v", v, out)
	}
	if _, v, _ := run(t, newCall(t, "fingerprint", flags{"algorithm": "1"}, input)); v != refusal(client.CodeTooShort) {
		t.Errorf("%+v", v)
	}
}

func TestCutWAV(t *testing.T) {
	fake(t, "")
	dir := t.TempDir()
	for name, tc := range map[string]struct {
		size string
		want contract.Verdict
	}{
		"whole": {"\x08\x00\x00\x00", contract.Verdict{}},
		"cut":   {"\x40\x00\x00\x00", refusal(client.CodeDamaged)},
		"piped": {"\xff\xff\xff\xff", contract.Verdict{}},
	} {
		input := writeFile(t, filepath.Join(dir, name), "RIFF"+tc.size+"WAVEdata")
		if _, v, _ := run(t, newCall(t, "fingerprint", nil, input)); v != tc.want {
			t.Errorf("%s: %+v", name, v)
		}
		out, v, _ := run(t, newCall(t, "fingerprint", flags{"allow-damaged": "true"}, input))
		if data, _ := out.Data.(fields); v.Exit != 0 || (data["damaged_count"] == 1) != (name == "cut") {
			t.Errorf("allowed %s: %+v %v", name, v, data)
		}
	}
}
