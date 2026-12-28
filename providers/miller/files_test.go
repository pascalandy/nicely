package miller

import (
	"errors"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/providers/miller/client"
	"github.com/pascalandy/nicely/sdk/contract"
)

// TestArguments checks the words that reach mlr.
func TestArguments(t *testing.T) {
	const start = "--norc -M --no-shell -x "
	for _, tc := range []struct {
		verb  string
		flags flags
		lists map[string][]string
		args  []string
		want  string
	}{
		{"cat", flags{"to": "json", "output": "o", "ragged": "true", "number": "false"}, nil, []string{"a.csv"}, start + "--icsv --ojson --allow-ragged-csv-input --from a.csv cat"},
		{"cat", flags{"decompress": "gzip"}, nil, []string{"packed.csv"}, start + "--icsv --ojsonl --gzin --from packed.csv cat"},
		{"cat", nil, nil, []string{"-a.csv", "b.csv"}, start + "--icsv --ojsonl --from ./-a.csv --from b.csv cat"},
		{"cat", flags{"from": "csv"}, nil, []string{"link/../a.csv"}, start + "--icsv --ojsonl --from link/../a.csv cat"},
		{"sort", nil, map[string][]string{"by": {"b:numeric-desc", "a"}}, []string{"a.csv"}, start + "--icsv --ojsonl --from a.csv sort -nr b -f a"},
		{"step", flags{"steppers": "ewma", "fields": "a"}, nil, []string{"a.csv"}, start + "--icsv --ojsonl --from a.csv step -a ewma -f a -d 0.5"},
		{"gsub", flags{"field-pattern": "^a"}, nil, []string{"-x", "-y", "a.csv"}, start + `--icsv --ojsonl --from a.csv gsub -r -f ^a \x2dx \x2dy`},
		{"tail", flags{"start": "3"}, nil, []string{"a.csv"}, start + "--icsv --ojsonl --from a.csv tail -n +3"},
		{"sec2gmt", flags{"fields": "a", "decimals": "3", "unit": "millis"}, nil, []string{"a.csv"}, start + "--icsv --ojsonl --from a.csv sec2gmt -3 --millis a"},
		{"join", flags{"left": "l.json", "on": "a"}, nil, []string{"a.csv"}, start + "--icsv --ojsonl --from a.csv join -f l.json -j a --ijson"},
		{"put", flags{"timezone": "UTC"}, map[string][]string{"define": {"k=1"}}, []string{"$b = @k", "a.csv"}, start + "--icsv --ojsonl --tz=UTC --from a.csv put -s k=1 -e $b = @k"},
		{"cat", flags{"nesting-separator": "-xI"}, nil, []string{"a.csv"}, start + "--icsv --ojsonl --flatsep=-xI --from a.csv cat"},
		{"put", nil, nil, []string{"-ab", "a.csv"}, start + "--icsv --ojsonl --from a.csv put -e  -ab"},
		{"tee", flags{"output": "o.jsonl"}, nil, []string{"a.csv"}, "START put " + client.KeepText + " then tee --ojsonl"},
		{"cat", flags{"output": "o.csvlite", "to": "csvlite"}, nil, []string{"a.csv"}, "START cat then flatten then tee --ojsonl --jvquoteall"},
		{"cat", flags{"to": "dkvpx", "output": "o"}, nil, []string{"a.csv"}, "START --icsv -o dkvpx --from a.csv cat then flatten then tee --ojsonl --jvquoteall"},
		{"join", flags{"left": "l.json", "left-format": "dkvpx", "on": "a"}, nil, []string{"a.csv"}, start + "--icsv --ojsonl --from a.csv join -f l.json -j a -i dkvpx"},
		{"seqgen", flags{"stop": "3"}, nil, nil, start + "--icsv --ojsonl -n seqgen --stop 3"},
		{"lecat", nil, nil, []string{"-a.csv"}, "lecat --mono ./-a.csv"},
	} {
		for _, dry := range []string{"false", "true"} {
			t.Run(tc.verb+" "+tc.want+" dry "+dry, func(t *testing.T) {
				dir := t.TempDir()
				t.Chdir(dir)
				log := filepath.Join(t.TempDir(), "log")
				fake(t, `printf '%s\n' "$*" > '`+log+`'; echo "$MLRRC $MLR_NO_SHELL" >> '`+log+`'; echo '{}'`)
				for _, name := range []string{"a.csv", "-a.csv", "b.csv", "l.json"} {
					put(t, dir, name, "a\n1\n")
				}
				put(t, dir, "packed.csv", "\x1f\x8b\x08\x00\x00\x00\x00\x00\x00\x03\x03\x00\x00\x00\x00\x00\x00\x00\x00\x00")
				// The file beside the target of the link proves that the path keeps its meaning.
				other := t.TempDir()
				put(t, other, "a.csv", "a\n2\n")
				if err := os.Mkdir(filepath.Join(other, "sub"), 0o700); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(filepath.Join(other, "sub"), filepath.Join(dir, "link")); err != nil {
					t.Fatal(err)
				}
				call := newCall(t, tc.verb, maps.Clone(tc.flags), tc.args...)
				if call.Flags == nil {
					call.Flags = flags{}
				}
				call.Flags["dry-run"] = dry
				call.Lists = tc.lists
				run(t, call)
				want := tc.want
				text, _ := os.ReadFile(log)
				if rest, part := strings.CutPrefix(want, "START "); part {
					if !strings.Contains(string(text), " "+rest+" ") || strings.Contains(string(text), " "+rest+" -") {
						t.Errorf("got  %s\nwant %s", text, rest)
					}
					return
				}
				if strings.Contains(want, "--ojson") {
					want += " then put " + client.KeepText
				}
				if string(text) != want+"\n__none__ 1\n" {
					t.Errorf("got  %s\nwant %s", text, want)
				}
			})
		}
	}
}

// teeFile makes a fake mlr tee that writes the file after its format.
const teeFile = `prev=; for a; do case "$prev $a" in --o*" --"*) ;; --ocsv*|--odkvp*) echo a=1 > "$a"; wrote=1;; esac; prev=$a; done
`

// parts makes a fake mlr split that writes two files in the folder that follows --folder.
const parts = `case "$*" in *--folder*) ;; *) echo a; echo 1; exit 0;; esac
case "$*" in *"--jvquoteall --folder"*) while [ "$1" != --folder ]; do shift; done; echo '{"a":"1"}' > "$2/split_1.jsonl"; echo '{"a":"2"}' > "$2/split_2.jsonl"; exit 0;; esac
while [ "$1" != --folder ]; do shift; done; printf 'a\n1\n' > "$2/split_1.csv"; printf 'a\n2\n' > "$2/split_2.csv"`

func TestSplit(t *testing.T) {
	fake(t, parts)
	dir := t.TempDir()
	in := put(t, dir, "in.csv", "a\n1\n2\n")
	folder := filepath.Join(dir, "parts")
	if err := os.Mkdir(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	f := flags{"size": "1", "output-dir": folder}
	put(t, folder, "split_2.csv", "mine\n")
	if v, _ := run(t, newCall(t, "split", f, in)); v != (contract.Verdict{Lead: contract.ConfirmationRequired, Exit: contract.ExitUsage}) {
		t.Fatalf("occupied: %+v", v)
	}
	if _, err := os.Stat(filepath.Join(folder, "split_1.csv")); !os.IsNotExist(err) {
		t.Fatal("a refused split left its first file")
	}
	f["force"] = "true"
	v, data := run(t, newCall(t, "split", f, in))
	if v.Exit != 0 || data["files"] != 2 || data["bytes_written"] != int64(8) {
		t.Fatalf("%+v %v", v, data)
	}
	if text, _ := os.ReadFile(filepath.Join(folder, "split_2.csv")); string(text) != "a\n2\n" {
		t.Fatalf("got %q", text)
	}
}

// TestTeeStaysPrivate checks the mode of the file that mlr opens itself, and the flat copy of nested values.
func TestTeeStaysPrivate(t *testing.T) {
	log := filepath.Join(t.TempDir(), "log")
	fake(t, `printf '%s\n' "$*" > '`+log+`'; prev=; for a; do if [ "$prev $a" = "--ocsv ${a#--}" ]; then /bin/ls -l "$a" >> '`+log+`'; fi; prev=$a; done; `+teeFile+`if [ -n "$wrote" ]; then echo '{"a":1}'; else echo a=1; fi`)
	dir := t.TempDir()
	in, out := put(t, dir, "in.json", "{\"a\":1}\n"), filepath.Join(dir, "out.csv")
	v, data := run(t, newCall(t, "tee", flags{"output": out}, in))
	text, _ := os.ReadFile(log)
	if v.Exit != 0 || data["count"] != 1 || !strings.Contains(string(text), " flatten then tee --ocsv ") || !strings.Contains(string(text), "\n-rw-------") {
		t.Errorf("%+v %v\n%s", v, data, text)
	}
}

func TestNewFilesFollowTheUmask(t *testing.T) {
	old := syscall.Umask(0o077)
	defer syscall.Umask(old)
	dir := t.TempDir()
	in := put(t, dir, "in.csv", "a\n1\n")
	fake(t, table)
	if v, _ := run(t, newCall(t, "cat", flags{"output": filepath.Join(dir, "out.csv")}, in)); v.Exit != 0 {
		t.Fatalf("%+v", v)
	}
	fake(t, parts)
	if v, _ := run(t, newCall(t, "split", flags{"size": "1", "output-dir": dir}, in)); v.Exit != 0 {
		t.Fatalf("%+v", v)
	}
	for _, name := range []string{"out.csv", "split_1.csv", "split_2.csv"} {
		info, err := os.Stat(filepath.Join(dir, name))
		if err != nil || info.Mode().Perm()&0o077 != 0 {
			t.Errorf("%s: %v, %v", name, info, err)
		}
	}
}

// TestPartialSplit reports the file that reached its path before a later one failed.
func TestPartialSplit(t *testing.T) {
	res := client.SplitResult{Files: []client.File{{Path: "a", Bytes: 2}, {Path: "b", Bytes: 3}}, Published: 1}
	out := splitAnswer(newCall(t, "split", nil), client.Request{}, res, &client.Error{Code: client.CodeOutputConflict, Path: "b"})
	data, _ := out.Data.(map[string]any)
	if len(out.Errors) != 1 || data["files"] != 1 || data["bytes_written"] != int64(2) {
		t.Errorf("%+v", out)
	}
	res.Published = 0
	if out := splitAnswer(newCall(t, "split", nil), client.Request{}, res, errors.New("x")); out.Data != nil {
		t.Errorf("no file was written: %+v", out)
	}
}
