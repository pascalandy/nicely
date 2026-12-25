package rsgain

import (
	"bytes"
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/providers/rsgain/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestChanges(t *testing.T) {
	fake(t, answer)
	song, tagged := read(t, os.Getenv("FIXTURES")+"/song.mp3"), read(t, os.Getenv("FIXTURES")+"/tagged.mp3")
	for _, tc := range []struct {
		name, path string
		flags      flags
		files      []string
		changed    string
		want       []byte
	}{
		{"tag a copy", "rsgain tag", flags{"output": "new.mp3"}, []string{"song.mp3"}, "new.mp3", tagged},
		{"tag in place", "rsgain tag", flags{"force": "true"}, []string{"song.mp3"}, "song.mp3", tagged},
		{"tag drops the album gain", "rsgain tag", flags{"force": "true"}, []string{"album.mp3"}, "album.mp3", tagged},
		{"tag through a link and a parent", "rsgain tag", flags{"output": "link/../new.mp3"}, []string{"song.mp3"}, "deep/new.mp3", tagged},
		{"replace another file", "rsgain untag", flags{"output": "ape.mp3", "force": "true"}, []string{"tagged.mp3"}, "ape.mp3", song},
		{"untag in place", "rsgain untag", flags{"force": "true"}, []string{"tagged.mp3"}, "tagged.mp3", song},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := fixtures(t)
			if err := os.MkdirAll(dir+"/deep/er", 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink("deep/er", dir+"/link"); err != nil {
				t.Fatal(err)
			}
			c := call(t, dir, tc.path, tc.flags, tc.files...)
			before := snapshot(t, dir)
			c.Flags["dry-run"] = "true"
			if out := run(t, c); len(out.Errors) != 0 || !bytes.Equal(snapshot(t, dir), before) {
				t.Fatalf("dry run: %+v", out)
			}
			delete(c.Flags, "dry-run")
			if out := run(t, c); len(out.Errors) != 0 {
				t.Fatalf("got %+v", out)
			}
			if !bytes.Equal(read(t, dir+"/"+tc.changed), tc.want) {
				t.Fatal("the published file differs from the file that rsgain wrote")
			}
		})
	}
}

// snapshot returns the names and the content of the files of dir.
func snapshot(t *testing.T, dir string) []byte {
	t.Helper()
	var all bytes.Buffer
	if err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		all.WriteString(path)
		if err == nil && d.Type().IsRegular() {
			all.Write(read(t, path))
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return all.Bytes()
}

// TestBadWrites proves that no file changes when rsgain exits 0 with a wrong result.
func TestBadWrites(t *testing.T) {
	for name, body := range map[string]string{
		"no tags":       strings.Replace(answer, "tags=tagged.mp3", "tags=song.mp3", 1),
		"other sound":   strings.Replace(answer, `cp "$FIXTURES/$tags" "$a"`, `cat "$FIXTURES/tagged.mp3" "$FIXTURES/song.mp3" > "$a"`, 1),
		"cut file":      strings.Replace(answer, `cp "$FIXTURES/$tags" "$a"`, `head -c 1500 "$FIXTURES/tagged.mp3" > "$a"`, 1),
		"other measure": strings.ReplaceAll(answer, "16.13", "16.14"),
	} {
		t.Run(name, func(t *testing.T) {
			fake(t, body)
			dir := fixtures(t)
			before := snapshot(t, dir)
			for _, f := range []flags{{"force": "true"}, {"output": "new.mp3"}} {
				out := run(t, call(t, dir, "rsgain tag", f, "song.mp3"))
				if v := registry(t).Decide(out); v != (contract.Verdict{Lead: contract.Runtime, Exit: contract.ExitRuntime}) {
					t.Fatalf("got %+v", out)
				}
			}
			if !bytes.Equal(snapshot(t, dir), before) {
				t.Fatal("a file changed")
			}
		})
	}
}

func TestInputChangedDuringRun(t *testing.T) {
	dir := fixtures(t)
	fake(t, answer+"echo more >> '"+dir+"/song.mp3'\n")
	out := run(t, call(t, dir, "rsgain tag", flags{"force": "true"}, "song.mp3"))
	if v := registry(t).Decide(out); v != (contract.Verdict{Lead: client.CodeOutputConflict, Exit: contract.ExitRuntime}) {
		t.Fatalf("got %+v", out)
	}
	if !bytes.HasSuffix(read(t, dir+"/song.mp3"), []byte("more\n")) {
		t.Fatal("the change of the other program is lost")
	}
}

// TestOutputChangedDuringRun writes the other output before rsgain measures, when the command only read the input.
func TestOutputChangedDuringRun(t *testing.T) {
	for _, old := range []string{"", "old"} {
		dir := fixtures(t)
		output := dir + "/new.mp3"
		if old != "" {
			if err := os.WriteFile(output, []byte(old), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		fake(t, "echo other > '"+output+"'\n"+answer)
		out := run(t, call(t, dir, "rsgain tag", flags{"force": "true", "output": "new.mp3"}, "song.mp3"))
		if v := registry(t).Decide(out); v != (contract.Verdict{Lead: client.CodeOutputConflict, Exit: contract.ExitRuntime}) {
			t.Fatalf("got %+v", out)
		}
		if string(read(t, output)) != "other\n" {
			t.Fatal("the file of the other program is lost")
		}
	}
}

func TestPartialAlbum(t *testing.T) {
	fake(t, answer)
	dir := fixtures(t)
	if err := os.Mkdir(dir+"/shut", 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(dir+"/album.mp3", dir+"/shut/album.mp3"); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir+"/shut", 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir+"/shut", 0o700) })
	out := run(t, call(t, dir, "rsgain album tag", flags{"force": "true"}, "song.mp3", "shut/album.mp3", "tagged.mp3"))
	if v := registry(t).Decide(out); v != (contract.Verdict{Lead: contract.Runtime, Exit: contract.ExitRuntime}) {
		t.Fatalf("got %+v", out)
	}
	if len(out.Results) != 2 || len(out.Results[0].Errors) != 0 || out.Results[1].Errors[0].Code != client.CodePermissionDenied {
		t.Fatalf("got %+v", out.Results)
	}
}

func TestCancel(t *testing.T) {
	for sig, want := range map[syscall.Signal]contract.Verdict{
		syscall.SIGINT:  {Lead: contract.Interrupted, Exit: contract.ExitInterrupted},
		syscall.SIGTERM: {Lead: contract.Terminated, Exit: contract.ExitTerminated},
	} {
		dir := fixtures(t)
		marker := filepath.Join(t.TempDir(), "started")
		fake(t, "touch '"+marker+"'; sleep 30")
		c := call(t, dir, "rsgain album tag", flags{"force": "true"}, "song.mp3", "ape.mp3")
		providertest.Cancels(t, registry(t), providertest.CancelCase{Marker: marker, Signal: sig, Want: want, Paths: []string{dir}},
			func(ctx context.Context) contract.Outcome { return Provider.Handlers[c.Path](ctx, c) })
	}
}
