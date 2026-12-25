package sevenzip

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/providers/sevenzip/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

// logged makes the fake 7z write each argument on one line of a file, and returns a reader of that file.
func logged(t *testing.T, extra string) func() []string {
	t.Helper()
	log := filepath.Join(t.TempDir(), "log")
	tool(t, `for one; do echo "$one" >> "`+log+`"; done
`+extra)
	return func() []string {
		data, err := os.ReadFile(log)
		if err != nil {
			t.Fatal(err)
		}
		_ = os.Remove(log)
		return strings.Split(strings.TrimSpace(string(data)), "\n")
	}
}

// 7z drops "link/.." as text, so it must never see such a path. An operand never looks like a switch either.
func TestPathsThatTheToolReads(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	for _, folder := range []string{"real/nested", "-dash", "sub"} {
		if err := os.MkdirAll(folder, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink("real/nested", "link"); err != nil {
		t.Fatal(err)
	}
	put(t, "in.txt", "hello")
	put(t, "-in.txt", "hello")
	put(t, "real/x.7z", "archive")
	args := logged(t, strings.Replace(extracts, "MORE", "", 1)+`
if [ "$1" = a ]; then for one; do case "$one" in -v*) for out; do [ "$out" = -- ] && break; stage="$out"; done; echo volume > "$stage.001"; printf '\nAdd new data to archive: 1 folder, 2 files, 13 bytes\n'; exit 0;; esac; done; fi`)
	size := flags{"volume-size": "10m"}
	for _, tc := range []struct {
		path  string
		args  []string
		flags flags
		makes string
	}{
		{"create", []string{"link/../o.7z", "in.txt"}, nil, "real/o.7z"},
		{"create", []string{"sub//p.7z", "sub//.//..//in.txt"}, nil, "sub/p.7z"},
		{"sfx", []string{"sub//p.run", ".//in.txt"}, nil, "sub/p.run"},
		{"split", []string{"sub//w.7z", "in.txt"}, size, "sub/w.7z.001"},
		{"list", []string{"real//x.7z"}, nil, "real/x.7z"},
		{"test", []string{"real/.//x.7z"}, nil, "real/x.7z"},
		{"create", []string{"-dash/o.7z", "-in.txt"}, nil, "-dash/o.7z"},
		{"sfx", []string{"link/../o.run", "in.txt"}, nil, "real/o.run"},
		{"split", []string{"link/../v.7z", "in.txt"}, size, "real/v.7z.001"},
		{"split", []string{"sub/v.7z", "in.txt"}, size, "sub/v.7z.001"},
		{"split", []string{"-dash/v.7z", "in.txt"}, size, "-dash/v.7z.001"},
		{"extract", []string{"link/../x.7z", "link/../new"}, nil, "real/new/a.txt"},
		{"extract", []string{"real/x.7z", "-dash/new/"}, nil, "-dash/new/a.txt"},
		{"list", []string{"link/../x.7z"}, nil, "real/x.7z"},
		{"test", []string{"link/../x.7z"}, nil, "real/x.7z"},
	} {
		for _, dry := range []string{"true", "false"} {
			call := flags{"dry-run": dry}
			for key, value := range tc.flags {
				call[key] = value
			}
			got := verdict(t, provider.Call{Path: "sevenzip " + tc.path, Args: tc.args, Flags: call, JSON: true})
			if got.Exit != 0 {
				t.Errorf("%s %v dry=%s: %+v", tc.path, tc.args, dry, got)
			}
		}
		if _, err := os.Lstat(tc.makes); err != nil {
			t.Errorf("%s %v: %v", tc.path, tc.args, err)
		}
		words := args()
		for i, word := range words {
			if strings.Contains(word, "..") && word != "sub/../in.txt" || strings.Contains(word, "//") || strings.HasPrefix(word, "-dash") {
				t.Errorf("%s: 7z reads %q", tc.path, word)
			}
			if word == "--" && !slices.Contains(words[:i], "-spd") {
				t.Errorf("%s: wildcards are on", tc.path)
			}
		}
	}
	if left, _ := filepath.Glob(filepath.Join(dir, ".ncly-*")); len(left) != 0 {
		t.Errorf("left %v", left)
	}
}

func TestFlagsReachTheTool(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	put(t, "in.txt", "hello")
	if err := os.Symlink("nowhere", "gone"); err != nil {
		t.Fatal(err)
	}
	args := logged(t, `[ "$1" != b ] || { printf 'Avr:   100  100  3000  3000  |  100  100  3000  3000\nTot:  100  3000  3000\n'; exit 0; }`)
	for _, tc := range []struct {
		path  string
		args  []string
		flags flags
		want  []string
	}{
		{"create", []string{"o.tar", "gone"}, flags{"keep-links": "true"}, []string{"-snl", "-ttar", "gone"}},
		{"benchmark", nil, flags{"passes": "2", "threads": "3", "dictionary": "20"}, []string{"b", "2", "-mmt=3", "-md=20"}},
	} {
		got := verdict(t, provider.Call{Path: "sevenzip " + tc.path, Args: tc.args, Flags: tc.flags, JSON: true})
		words := args()
		if got.Exit != 0 || slices.ContainsFunc(tc.want, func(word string) bool { return !slices.Contains(words, word) }) {
			t.Errorf("%s: %+v %v", tc.path, got, words)
		}
	}
	if got := verdict(t, provider.Call{Path: "sevenzip create", Args: []string{"p.tar", "gone"}, JSON: true}); got.Lead != client.CodeFileNotFound {
		t.Errorf("a link to nothing without --keep-links: %+v", got)
	}
	for _, bad := range []flags{{"passes": "0"}, {"passes": "11"}, {"threads": "0"}, {"threads": "65"}, {"dictionary": "17"}, {"dictionary": "28"}} {
		if got := verdict(t, provider.Call{Path: "sevenzip benchmark", Flags: bad, JSON: true}); got.Lead != contract.UsageInvalid {
			t.Errorf("%v: %+v", bad, got)
		}
	}
}

// As text, .1000 comes before .101. The answer gives the volumes by number.
func TestManyVolumes(t *testing.T) {
	dir := t.TempDir()
	in := put(t, filepath.Join(dir, "in.txt"), "hello")
	tool(t, `if [ "$1" = a ]; then for out; do [ "$out" = -- ] && break; stage="$out"; done
i=1; while [ $i -le 1001 ]; do n=$i; [ $i -ge 10 ] || n=0$n; [ $i -ge 100 ] || n=0$n; echo x > "$stage.$n"; i=$((i+1)); done
printf '\nAdd new data to archive: 1 folder, 2 files, 13 bytes\n'; exit 0; fi`)
	call := provider.Call{Path: "sevenzip split", Args: []string{filepath.Join(dir, "v.7z"), in}, Flags: flags{"volume-size": "1k"}, JSON: true, Printer: printer(t)}
	out := Provider.Handlers[call.Path](t.Context(), call)
	data, _ := out.Data.(map[string]any)
	volumes, _ := data["volumes"].([]string)
	if out.Data == nil || len(volumes) != 1001 || volumes[1000] != filepath.Join(dir, "v.7z.1001") || volumes[100] != filepath.Join(dir, "v.7z.101") {
		t.Errorf("%+v %d volumes", out.Errors, len(volumes))
	}
}

// Each path of the answer must lead to its file, also through "link/..".
func TestVolumesKeepTheGivenPath(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	if err := os.MkdirAll("real/nested", 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("real/nested", "link"); err != nil {
		t.Fatal(err)
	}
	put(t, "in.txt", "hello")
	tool(t, `if [ "$1" = a ]; then for out; do [ "$out" = -- ] && break; stage="$out"; done; echo x > "$stage.001"; printf '\nAdd new data to archive: 1 folder, 2 files, 13 bytes\n'; exit 0; fi`)
	call := provider.Call{Path: "sevenzip split", Args: []string{"link/../v.7z", "in.txt"}, Flags: flags{"volume-size": "1k"}, JSON: true, Printer: printer(t)}
	out := Provider.Handlers[call.Path](t.Context(), call)
	data, _ := out.Data.(map[string]any)
	if volumes, _ := data["volumes"].([]string); !slices.Equal(volumes, []string{"link/../v.7z.001"}) {
		t.Errorf("%+v %v", out.Errors, volumes)
	}
	again := Provider.Handlers[call.Path](t.Context(), call)
	if len(again.Errors) != 1 || !strings.Contains(again.Errors[0].Message, "link/../v.7z.001") {
		t.Errorf("occupied: %+v", again.Errors)
	}
}
