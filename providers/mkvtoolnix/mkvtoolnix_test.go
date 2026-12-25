package mkvtoolnix

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/sdk/provider"
)

func TestProvider(t *testing.T) {
	if err := provider.Check(Provider); err != nil {
		t.Fatal(err)
	}
}

func TestReads(t *testing.T) {
	s := tool(t, "")
	for _, tc := range []struct {
		verb  string
		flags flags
		args  []string
		key   string
		want  any
		text  string
	}{
		{"inspect", nil, []string{s.dir + "/a.mkv"}, "duration_ms", int64(2000), "Matroska, tracks: 2\n0. video: C \n1. audio: C \n"},
		{"types", nil, nil, "count", 2, "Matroska files: mk3d mkv\nTrueHD: thd+ac3 true-hd\n"},
		{"types", flags{"find": "MKV"}, nil, "count", 1, "Matroska files: mk3d mkv\n"},
		{"languages", nil, nil, "count", 2, "French: fre fre fr\nLocal use: qaa-qtz qaa-qtz \n"},
		{"languages", flags{"find": "zz"}, nil, "count", 0, "No row matches.\n"},
		{"stereo-modes", nil, nil, "count", 2, "0. none: no emphasis\n10. phono_riaa: phono filter (RIAA)\n"},
		{"audio-emphases", nil, nil, "count", 2, "0. none: no emphasis\n10. phono_riaa: phono filter (RIAA)\n"},
		{"features", nil, nil, "count", 1, "FLAC\n"},
	} {
		call := newCall(t, tc.verb, tc.flags, tc.args...)
		if v, data := run(t, call); v.Exit != 0 || data[tc.key] != tc.want {
			t.Errorf("%s: %+v %v", tc.verb, v, data)
		}
		var stdout bytes.Buffer
		call.JSON, call.Stdout = false, &stdout
		if run(t, call); stdout.String() != tc.text {
			t.Errorf("%s: %q", tc.verb, stdout.String())
		}
	}
}

func TestListShapes(t *testing.T) {
	for _, script := range []string{"exit 0", "echo odd; exit 0", "echo odd >&2; exit 2"} {
		tool(t, script)
		for _, verb := range []string{"types", "languages", "stereo-modes", "audio-emphases", "features"} {
			if v, _ := run(t, newCall(t, verb, nil)); v != failed {
				t.Errorf("%s after %q: %+v", verb, script, v)
			}
		}
	}
}

func TestTruncated(t *testing.T) {
	s := tool(t, "")
	whole := film("matroska", 1, 2)
	path := s.input(t, "cut.mkv", whole[:len(whole)-1], described("Matroska", "video"))
	call := newCall(t, "inspect", nil, path)
	if v, data := run(t, call); v.Exit != 0 || data["truncated"] != true {
		t.Errorf("%+v %v", v, data)
	}
	var stdout bytes.Buffer
	call.JSON, call.Stdout = false, &stdout
	if run(t, call); !strings.HasSuffix(stdout.String(), "The file is cut short or damaged.\n") {
		t.Errorf("%q", stdout.String())
	}
}

func TestWrites(t *testing.T) {
	old := syscall.Umask(0o077)
	defer syscall.Umask(old)
	for _, tc := range []struct {
		verb  string
		flags flags
		args  string
		made  string
		keys  fields
	}{
		{"merge", nil, "out a.mkv", "out", fields{"track_count": 2, "frame_count": int64(2), "content_bytes": int64(10), "settings_applied": 0}},
		{"append", nil, "out a.mkv a.mkv", "out", fields{"track_count": 2}},
		{"join", nil, "out a.ts a.ts", "out", fields{"webm": false}},
		{"split", flags{"duration": "1s"}, "a.mkv out.mkv", "out-001.mkv out-002.mkv", fields{"part_count": 2, "frame_count": int64(4), "linked_count": 0}},
	} {
		s := tool(t, "")
		s.input(t, "a.ts", "ts", described("MPEG transport stream", "video", "audio"))
		var args []string
		for name := range strings.FieldsSeq(tc.args) {
			args = append(args, filepath.Join(s.dir, name))
		}
		dry := flags{"dry-run": "true"}
		for k, v := range tc.flags {
			dry[k] = v
		}
		before := names(t, s.dir)
		if v, data := run(t, newCall(t, tc.verb, dry, args...)); v.Exit != 0 || data["overwrite"] != false || names(t, s.dir) != before {
			t.Errorf("dry run of %s: %+v %v", tc.verb, v, data)
		}
		var stdout bytes.Buffer
		call := newCall(t, tc.verb, tc.flags, args...)
		call.JSON, call.Stdout = false, &stdout
		v, data := run(t, call)
		if v.Exit != 0 || names(t, s.dir) != before+" "+tc.made || !strings.HasPrefix(stdout.String(), `Wrote "`) {
			t.Errorf("%s: %+v %s %q", tc.verb, v, names(t, s.dir), stdout.String())
		}
		for key, want := range tc.keys {
			if data[key] != want {
				t.Errorf("%s: %s is %v", tc.verb, key, data[key])
			}
		}
		for name := range strings.FieldsSeq(tc.made) {
			info, err := os.Stat(filepath.Join(s.dir, name))
			raw, _ := os.ReadFile(filepath.Join(s.dir, name))
			if err != nil || info.Mode().Perm() != 0o600 || string(raw) != film("matroska", 1, 2) {
				t.Errorf("%s: %v %v", name, info, err)
			}
		}
	}
}

// TestArguments checks what mkvmerge gets, with names that it would read as options, operators, or option files.
func TestArguments(t *testing.T) {
	log := filepath.Join(t.TempDir(), "log")
	s := tool(t, `case "$1" in -J) ;; *) echo "$all" > '`+log+`';; esac`)
	t.Chdir(s.dir)
	for _, name := range []string{"@x", "+y", "-z"} {
		s.input(t, name, film("matroska", 1, 2), described("Matroska", "video", "audio"))
	}
	s.input(t, "v.vob", "ps", described("MPEG program stream", "video", "audio"))
	s.input(t, "v2.vob", "ps", described("MPEG program stream", "video", "audio"))
	for _, tc := range []struct {
		verb  string
		flags flags
		args  []string
		want  string
		// refused tells that the fake output has other tracks than the call asks.
		refused bool
	}{
		{"merge", flags{"audio-tracks": "1:none", "drop-chapters": "0;1"}, []string{"(out", "@x", "+y"}, "--track-order 0:0,1:0,0:1 --no-chapters ./@x --no-audio --no-chapters ./+y", true},
		{"merge", flags{"title": "", "track-order": "0:1"}, []string{"out", "v.vob"}, "--title  --track-order 0:1,0:0 ( ./v.vob )", true},
		{"append", flags{"append-mode": "track"}, []string{"-o", "-z", "@x"}, "--append-mode track --track-order 0:0,0:1 ./-z + ./@x", false},
		{"join", nil, []string{"o2", "v.vob", "v2.vob"}, "--track-order 0:0,0:1 ( ./v.vob ./v2.vob )", false},
		{"split", flags{"parts": "1s-00:00:01.5,+1.5s-", "link": "true"}, []string{"@x", "p.mkv"}, "--link --split parts:1s-00:00:01.5,+1.5s- --track-order 0:0,0:1 ./@x", false},
	} {
		v, _ := run(t, newCall(t, tc.verb, tc.flags, tc.args...))
		calls, err := os.ReadFile(log)
		if tc.refused != (v == failed) || !tc.refused && v.Exit != 0 {
			t.Errorf("%s: %+v", tc.verb, v)
		}
		if err != nil || !strings.HasPrefix(string(calls), "--gui-mode --output ./") || !strings.HasSuffix(string(calls), " "+tc.want+"\n") {
			t.Errorf("%s: %s", tc.verb, calls)
		}
	}
}

func TestLinkedFolders(t *testing.T) {
	s := tool(t, "")
	t.Chdir(s.dir)
	if err := os.MkdirAll("real/deep", 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("real/deep", "link"); err != nil {
		t.Fatal(err)
	}
	for verb, args := range map[string][]string{"merge": {"link/../m.mkv", "a.mkv"}, "split": {"a.mkv", "link/../s.mkv"}} {
		f := flags{}
		if verb == "split" {
			f["frames"] = "2"
		}
		if v, _ := run(t, newCall(t, verb, f, args...)); v.Exit != 0 {
			t.Errorf("%s: %+v", verb, v)
		}
	}
	if got := names(t, "real"); got != "deep m.mkv s-001.mkv s-002.mkv" {
		t.Error(got)
	}
}

func TestNotice(t *testing.T) {
	s := tool(t, "")
	t.Setenv("SAYS", "#GUI#warning 'a': odd")
	t.Setenv("ENDS", "1")
	for _, dry := range []string{"true", ""} {
		f := flags{}
		if dry != "" {
			f["dry-run"] = dry
		}
		out := write(t.Context(), newCall(t, "merge", f, s.dir+"/x.mkv", s.dir+"/a.mkv"))
		if len(out.Errors) != 0 || len(out.Warnings) != 1 || out.Warnings[0].Code != "MKVTOOLNIX_NOTICE" {
			t.Errorf("%+v", out)
		}
	}
}
