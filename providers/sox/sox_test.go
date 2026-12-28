package sox

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

// fake decodes a file by its first word, and writes a file that holds such a word.
// tone has four samples. cut declares four and has two. stereo has two channels, and fast another rate. empty has no sample, noise fails with exit 2, and half is a whole file with two samples.
// It logs its arguments, with the private folder as @. EXTRA can act before the answer.
const fake = `#!/bin/sh
if [ "$1" = --version ]; then echo 'sox:      SoX_ng v14.8.0.1'; exit 0; fi
[ -z "$SOX_OPTS$AUDIODEV" ] || exit 9
all="$*"; dir=$LADSPA_PATH
line="$all"; while :; do case "$line" in *"$dir"*) line="${line%%"$dir"*}@${line#*"$dir"}";; *) break;; esac; done
echo "$line" >> "$LOG"
file=; before=; last=
for a; do [ "$a" = s32 ] && file=$before; before=$last; last=$a; done
EXTRA
if [ "$1" = --i ]; then
  read -r word < "$last"; channels=1; rate=8000; count=4
  case $word in stereo) channels=2; count=2;; half) count=2;; fast) rate=16000;; empty) count=0;; esac
  printf "\nChannels       : %s\nSample Rate    : %s\nDuration       : 0 = %s samples ~ 0 CDDA sectors\nSample Encoding: 16-bit Signed Integer PCM\n" $channels $rate ${COUNT:-$count}
  [ -z "$COMMENTS" ] || printf "Comments       : \n%s\n\n" "$COMMENTS"
  exit 0
fi
case "$all" in
*' -t s32 --endian little -')
  read -r word < "$file"
  case $word in
  noise) echo "sox FAIL formats: can't open input file $file: RIFF header not found" >&2; exit 2;;
  cut) printf '\0\0\0\100\0\0\0\100'; echo 'sox WARN wav: premature EOF on input file' >&2;;
  empty) ;;
  half) printf '\0\0\0\100\0\0\0\100';;
  *) printf '\0\0\0\100\0\0\0\100\0\0\0\100\0\0\0\100';;
  esac; exit 0;;
*'--help-effect all') exec /bin/cat "$SOURCES/sox-help-effect.txt";;
*'--help-format all') exec /bin/cat "$SOURCES/sox-help-format.txt";;
*' --plot '*) echo '# gnuplot file'; exit 2;;
*' stat -j'*) echo '{"samples_read": 4, "rough_frequency": 300, "ebur128_integrated": -7.5,}' >&2; exit 0;;
*' stats -j'*) echo '{"overall": {"rms_level_db": -inf}, "channels": [{"peak_count": 1}]}' >&2; exit 0;;
*' stat -freq'*) exec /usr/bin/awk 'BEGIN { for (i = 0; i < 2048; i++) printf "%f  %f\n", i * 2, (i == 150 ? 9 : 1) }' >&2;;
*' noiseprof '*) echo 'Channel 0: 1.5, 2.5' > "$last"; exit 0;;
*' spectrogram '*) for a; do [ "$last" = -o ] && /bin/cp "$PICTURE" "$a"; last=$a; done; exit 0;;
esac
case "$all" in *-V3*) printf "\nOutput File    : 'x'\nChannels       : %s\nSample Rate    : 8000\n" ${MADE:-1} >&2;; esac
for a; do case "$a" in
*%4n*) echo tone > "${a%%%4n*}0001${a##*%4n}"; echo tone > "${a%%%4n*}0002${a##*%4n}"; echo empty > "${a%%%4n*}0003${a##*%4n}";;
"$dir"/*) [ -e "$a" ] || echo "$RESULT" > "$a";;
esac; done
exit 0
`

type (
	flags = map[string]string
	lists = map[string][]string
)

// tool puts the fake first, and gives the path of its log.
func tool(t *testing.T, extra string) string {
	t.Helper()
	bin, log := t.TempDir(), filepath.Join(t.TempDir(), "log")
	sources, err := filepath.Abs("sources")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bin, "sox"), []byte(strings.Replace(fake, "EXTRA", extra, 1)), 0o700); err != nil {
		t.Fatal(err)
	}
	for name, value := range map[string]string{
		"PATH": bin, "LOG": log, "SOURCES": sources, "PICTURE": picture(t), "RESULT": "tone", "COMMENTS": "", "SOX_OPTS": "--no-clobber", "AUDIODEV": "x",
	} {
		t.Setenv(name, value)
	}
	return log
}

func writeFile(t *testing.T, path, data string) string {
	t.Helper()
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func registry(t *testing.T) contract.Registry {
	t.Helper()
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	return m.Registry()
}

func newCall(t *testing.T, name string, f flags, l lists, args ...string) provider.Call {
	t.Helper()
	sub, err := fs.Sub(locales, "locales")
	if err != nil {
		t.Fatal(err)
	}
	bundle, err := i18n.Load(i18n.Locales(), sub)
	if err != nil {
		t.Fatal(err)
	}
	if f == nil {
		f = flags{}
	}
	return provider.Call{Path: "sox " + name, Args: args, Flags: f, Lists: l, JSON: true, Printer: bundle.Printer("en")}
}

func run(t *testing.T, c provider.Call) (contract.Verdict, fields) {
	t.Helper()
	out := Provider.Handlers[c.Path](t.Context(), c)
	data, _ := out.Data.(fields)
	return registry(t).Decide(out), data
}

// refuses checks both modes of a command that writes, and the only mode of a command that reads.
func refuses(t *testing.T, call provider.Call, want contract.Verdict, dir string) {
	t.Helper()
	switch strings.TrimPrefix(call.Path, "sox ") {
	case "inspect", "stats", "play", "list":
		before := names(t, dir)
		if v, data := run(t, call); v != want || data != nil || names(t, dir) != before {
			t.Errorf("%s: got %+v %v, want %+v", call.Path, v, data, want)
		}
	default:
		providertest.Refuses(t, Provider, call, want, dir)
	}
}

func names(t *testing.T, dir string) string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var list []string
	for _, e := range entries {
		list = append(list, e.Name())
	}
	return strings.Join(list, " ")
}

// inputs makes a folder with audio files, and enters it.
func inputs(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Chdir(dir)
	for _, word := range []string{"tone", "cut", "stereo", "fast", "empty", "noise"} {
		writeFile(t, word+".wav", word+"\n")
	}
	writeFile(t, "old.wav", "old")
	writeFile(t, "points.txt", "0.5\n")
	writeFile(t, "tone.raw", "tone\n")
	return dir
}

func usage(code contract.Code) contract.Verdict {
	return contract.Verdict{Lead: code, Exit: contract.ExitUsage}
}

func TestProvider(t *testing.T) {
	if err := provider.Check(Provider); err != nil {
		t.Fatal(err)
	}
}

func TestText(t *testing.T) {
	tool(t, "")
	inputs(t)
	for _, tc := range []struct {
		call provider.Call
		want string
	}{
		{newCall(t, "convert", flags{"dry-run": "true"}, nil, "tone.wav", "x.flac"), `Would write "x.flac": 0.0005 s, 8000 Hz, channels 1, 5 B.`},
		{newCall(t, "convert", nil, nil, "tone.wav", "x.flac"), `Wrote "x.flac": 0.0005 s, 8000 Hz, channels 1, 5 B.`},
		{newCall(t, "inspect", nil, nil, "tone.wav"), `"tone.wav": Signed Integer PCM, 0.0005 s, 8000 Hz, channels 1, 5 B.`},
		{newCall(t, "plot", flags{"effect": "bass 3"}, nil, "x.plt"), `Wrote "x.plt": 15 B.`},
		{newCall(t, "record", flags{"seconds": "1", "dry-run": "true"}, nil, "r.wav"), `Would record "r.wav".`},
		{newCall(t, "play", nil, nil, "tone.wav"), "Played files: 1, 0.001 s of input."},
		{newCall(t, "stats", flags{"loudness": "true"}, nil, "tone.wav"), `"tone.wav": 0.0005 s, peak 0.5, RMS 0.5.` + "\nIntegrated loudness: -7.5 LUFS."},
		{newCall(t, "list", nil, nil, "effects", "bass"), "bass: gain [frequency(100) [width[s|h|k|q|o]](0.5s)]\nbass gain [frequency(100) [width[s|h|k|q|o]](0.5s)]"},
	} {
		var stdout bytes.Buffer
		tc.call.JSON, tc.call.Stdout = false, &stdout
		if v, _ := run(t, tc.call); v.Exit != 0 || strings.TrimSpace(stdout.String()) != tc.want {
			t.Errorf("%s: %+v %q", tc.call.Path, v, stdout.String())
		}
	}
}
