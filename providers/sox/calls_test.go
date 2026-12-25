package sox

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// picture writes a small PNG file for the fake spectrogram.
func picture(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "p.png")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, image.NewGray(image.Rect(0, 0, 4, 2))); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	return path
}

// TestCalls checks the words that sox gets, and the numbers of the answer.
func TestCalls(t *testing.T) {
	for name, tc := range map[string]struct {
		verb  string
		flags flags
		lists lists
		args  []string
		log   string
		data  fields
		files string
	}{
		"convert": {"convert", flags{"rate": "8000", "bits": "16", "guard": "true", "volume": "-1", "compression": "5"}, lists{"comment": {"A=1", "B=2"}}, []string{"tone.wav", "x.flac"}, "-R --temp @ -V3 -G -v -1 -t wav @/f1.wav -r 8000 -b 16 -C 5 --comment A=1", fields{"samples": int64(4), "peak": 0.5, "rms": 0.5, "same_audio": true, "comments_kept": true}, "x.flac"},
		"bare":    {"convert", flags{"input-rate": "8000", "input-bits": "16", "input-encoding": "signed-integer", "input-endian": "big"}, nil, []string{"tone.raw", "x.wav"}, "-r 8000 -c 1 -b 16 -e signed-integer --endian big -t raw @/f1.raw -t wav @/f2.wav", fields{"samples": int64(4)}, "x.wav"},
		"damaged": {"convert", flags{"allow-damaged": "true"}, nil, []string{"cut.wav", "x.wav"}, "-R --temp @ -V3 -t wav @/f2.wav -t wav @/f3.wav", fields{"samples": int64(2)}, "x.wav"},
		"combine": {"combine", flags{"mode": "mix"}, lists{"volume": {"0.5", "2"}}, []string{"x.wav", "tone.wav", "tone.wav"}, "--combine mix -v 0.5 -t wav @/f1.wav -v 2 -t wav @/f2.wav -t wav @/f3.wav", fields{"samples": int64(4)}, "x.wav"},
		"effect":  {"effect", nil, lists{"effect": {`mcompand "0.1,0.1 -60,-20"`, "fir points.txt", "ladspa -r points.txt half"}}, []string{"tone.wav", "x.wav"}, "-t wav @/f2.wav mcompand 0.1,0.1 -60,-20 fir @/f3.txt ladspa -r f4.so half", fields{"samples": int64(4)}, "x.wav"},
		"silence": {"split", flags{"silence": "2", "threshold": "3"}, nil, []string{"tone.wav", "p%2n.wav"}, "-t wav @/part%4n.wav silence 1 0.01 3% 1 2 3% : newfile : restart", fields{"files": 2}, "p01.wav p02.wav"},
		"tones":   {"generate", flags{"length": "0.0005", "rate": "8000"}, lists{"tone": {"sine 440"}}, []string{"x.wav"}, "-r 8000 -c 1 -n -t wav @/f1.wav synth 0.0005 sine 440", fields{"samples": int64(4)}, "x.wav"},
		"quiet":   {"generate", flags{"length": "0.0005", "rate": "8000"}, nil, []string{"x.wav"}, "-r 8000 -c 1 -n -t wav @/f1.wav trim 0 0.0005", fields{"samples": int64(4)}, "x.wav"},
		"record":  {"record", flags{"seconds": "2", "device": "hw:1"}, nil, []string{"x.wav"}, "hw:1 -t wav @/f1.wav trim 0 2", fields{"samples": int64(4)}, "x.wav"},
		"profile": {"noise profile", nil, nil, []string{"tone.wav", "x.prof"}, "-n noiseprof @/f2.out", fields{"channels": 1, "bands": 2}, "x.prof"},
		"reduce":  {"noise reduce", flags{"profile": "points.txt", "amount": "0.2"}, nil, []string{"tone.wav", "x.wav"}, "pad 2048s 4096s noisered @/f3.txt 0.2 trim 2048s 4s", fields{"samples": int64(4)}, "x.wav"},
		"picture": {"spectrogram", flags{"width": "200", "light": "true", "raw": "false"}, nil, []string{"tone.wav", "x.png"}, "-n spectrogram -o @/f2.out -x 200 -l", fields{"width": 4, "height": 2, "colors": 1, "brightness": 0.0}, "x.png"},
		"plot":    {"plot", flags{"effect": "bass 3", "rate": "8000"}, nil, []string{"x.plt"}, "--plot gnuplot @/f2.wav -n bass 3", fields{"lines": 1, "rate": 8000.0}, "x.plt"},
		"play":    {"play", flags{"device": "hw:1"}, lists{"effect": {"gain -3"}}, []string{"tone.wav", "tone.wav"}, "hw:1 gain -3", fields{"files": int64(2), "input_seconds": 0.001}, ""},
		"stats":   {"stats", flags{"window": "0.1", "loudness": "true"}, nil, []string{"tone.wav"}, "stats -j -w 0.1", fields{"rough_frequency": 300.0, "integrated_lufs": -7.5}, ""},
		"inspect": {"inspect", nil, nil, []string{"stereo.wav", "tone.wav"}, "-R -D --temp @ -t wav @/f1.wav -t s32 --endian little -", fields{"channels": 2, "samples": int64(2), "total_seconds": 0.0008, "length_verified": true}, ""},
		"formats": {"list", nil, nil, []string{"formats"}, "--help-format all", fields{"count": 126}, ""},
		"effects": {"list", nil, nil, []string{"effects"}, "--help-effect all", fields{"count": 69}, ""},
	} {
		t.Run(name, func(t *testing.T) {
			log := tool(t, "")
			dir := inputs(t)
			if len(tc.lists["comment"]) > 0 {
				t.Setenv("COMMENTS", strings.Join(tc.lists["comment"], "\n"))
			}
			if name == "damaged" {
				t.Setenv("RESULT", "half")
			}
			before := names(t, dir)
			v, data := run(t, newCall(t, tc.verb, tc.flags, tc.lists, tc.args...))
			lines, _ := os.ReadFile(log)
			if v.Exit != 0 || !strings.Contains(string(lines), tc.log) {
				t.Fatalf("%+v %v\n%s", v, data, lines)
			}
			for key, want := range tc.data {
				if data[key] != want {
					t.Errorf("%s: got %v %T, want %v", key, data[key], data[key], want)
				}
			}
			for file := range strings.FieldsSeq(tc.files) {
				if info, err := os.Stat(file); err != nil || info.Size() == 0 {
					t.Error(err)
				}
			}
			if tc.files == "" && names(t, dir) != before {
				t.Error(names(t, dir))
			}
		})
	}
}

// TestSpectrum needs an input with a whole block.
func TestSpectrum(t *testing.T) {
	tool(t, `case "$all" in *' -t s32 '*) /usr/bin/awk 'BEGIN { for (i = 0; i < 4096; i++) printf "%s", "abcd" }'; exit 0;; esac`)
	t.Setenv("COUNT", "4096")
	dir := inputs(t)
	v, data := run(t, newCall(t, "spectrum", nil, nil, "tone.wav", "x.tsv"))
	if v.Exit != 0 || data["rows"] != 2048 || data["peak_frequency"] != 300.0 {
		t.Fatalf("%+v %v", v, data)
	}
	raw, _ := os.ReadFile(dir + "/x.tsv")
	if !strings.HasPrefix(string(raw), "block\tfrequency\tpower\n1\t0.000000\t1.000000\n") {
		t.Error(string(raw[:80]))
	}
	refuses(t, newCall(t, "spectrum", flags{"start": "0.1"}, nil, "tone.wav", "y.tsv"), usage("USAGE_INVALID"), dir)
}
