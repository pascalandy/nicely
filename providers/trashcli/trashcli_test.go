package trashcli

import (
	"bytes"
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

// moves stands for trash-put on one volume. The operand is the last argument.
const moves = `for o; do :; done
t="$XDG_DATA_HOME/Trash"; b="${o##*/}"
/bin/mkdir -p "$t/files" "$t/info"
/bin/mv "$o" "$t/files/$b"
printf '[Trash Info]\nPath=%s\nDeletionDate=2026-12-25T00:00:00\n' "$o" > "$t/info/$b.trashinfo"
printf "trash-put: .trashinfo created as %s.\ntrash-put: '%s' trashed in %s\n" "$t/info/$b.trashinfo" "$o" "$t" >&2`

func testPrinter(t *testing.T) *i18n.Printer {
	t.Helper()
	sub, err := fs.Sub(locales, "locales")
	if err != nil {
		t.Fatal(err)
	}
	bundle, err := i18n.Load(i18n.Locales(), sub)
	if err != nil {
		t.Fatal(err)
	}
	return bundle.Printer("en")
}

// fake gives the test its own home and a PATH that holds only a fake trash-put. No test runs the real one.
func fake(t *testing.T, body string) (dir string) {
	t.Helper()
	root := t.TempDir()
	dir = filepath.Join(root, "work")
	bin := filepath.Join(root, "bin")
	for _, path := range []string{dir, bin, filepath.Join(root, "home")} {
		if err := os.Mkdir(path, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin)
	t.Setenv("HOME", filepath.Join(root, "home"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(root, "data"))
	if body != "" {
		script := "#!/bin/sh\nif [ \"$1\" = --version ]; then echo 0.24.5.26; exit; fi\n" + body + "\n"
		if err := os.WriteFile(filepath.Join(bin, "trash-put"), []byte(script), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func write(t *testing.T, path, content string) string {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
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

func put(t *testing.T, path string, flags ...string) provider.Call {
	t.Helper()
	call := provider.Call{Path: "trashcli put", Args: []string{path}, Flags: map[string]string{}, Printer: testPrinter(t), JSON: true}
	for _, flag := range flags {
		call.Flags[flag] = "true"
	}
	return call
}

func TestProviderCheck(t *testing.T) {
	if err := provider.Check(Provider); err != nil {
		t.Fatal(err)
	}
}

func TestConfirmation(t *testing.T) {
	dir := fake(t, moves)
	note := write(t, filepath.Join(dir, "note"), "note")
	want := contract.Verdict{Lead: contract.ConfirmationRequired, Exit: contract.ExitUsage}
	if v := registry(t).Decide(handlePut(t.Context(), put(t, note))); v != want {
		t.Fatalf("got %+v", v)
	}
	out := handlePut(t.Context(), put(t, note, "dry-run"))
	if data := out.Data.(fields); len(out.Errors) != 0 || data["confirmation_required"] != true {
		t.Fatalf("%+v", out)
	}
	for _, tc := range []struct {
		answer string
		moved  bool
	}{{"n\n", false}, {"y\n", true}} {
		call := put(t, note)
		var stdout bytes.Buffer
		call.JSON, call.Mode, call.Stdin, call.Stdout = false, contract.Interactive, strings.NewReader(tc.answer), &stdout
		out := handlePut(t.Context(), call)
		_, err := os.Lstat(note)
		if (len(out.Errors) == 0) != tc.moved || (err != nil) != tc.moved || !strings.Contains(stdout.String(), "to the trash?") {
			t.Fatalf("%q: %+v %v %q", tc.answer, out, err, stdout.String())
		}
	}
}

func TestMovesTheNamedItem(t *testing.T) {
	dir := fake(t, moves)
	t.Chdir(dir)
	if err := os.MkdirAll("real/sub", 0o700); err != nil {
		t.Fatal(err)
	}
	for link, target := range map[string]string{"through": "real/sub", "alias": "real", "dangling": "none"} {
		if err := os.Symlink(target, link); err != nil {
			t.Fatal(err)
		}
	}
	write(t, "x", "wrong")
	write(t, "real/x", "right")
	write(t, "-dash", "dash")
	write(t, "two\nlines", "lines")
	for _, tc := range []struct{ path, gone, kind string }{
		{"through/../x", "real/x", "file"},
		{"-dash", "-dash", "file"},
		{"two\nlines", "two\nlines", "file"},
		{"alias/", "alias", "link"},
		{"dangling", "dangling", "link"},
		{"real/", "real", "folder"},
	} {
		out := handlePut(t.Context(), put(t, tc.path, "force"))
		if len(out.Errors) != 0 {
			t.Fatalf("%q: %+v", tc.path, out)
		}
		data := out.Data.(fields)
		if _, err := os.Lstat(tc.gone); err == nil || data["kind"] != tc.kind || data["trashed"] != true {
			t.Fatalf("%q: %v %v", tc.path, err, data)
		}
		if tc.gone == "real/x" {
			if got, err := os.ReadFile(data["trashed_path"].(string)); err != nil || string(got) != "right" {
				t.Fatalf("%q %v", got, err)
			}
		}
	}
	if got, err := os.ReadFile("x"); err != nil || string(got) != "wrong" {
		t.Fatalf("the other file changed: %q %v", got, err)
	}
}

func TestIgnoreMissing(t *testing.T) {
	dir := fake(t, "exit 9")
	for _, flags := range [][]string{{"ignore-missing"}, {"ignore-missing", "dry-run"}} {
		out := handlePut(t.Context(), put(t, filepath.Join(dir, "absent"), flags...))
		if data := out.Data.(fields); len(out.Errors) != 0 || data["missing"] != true {
			t.Fatalf("%+v", out)
		}
	}
}

func TestEnvironment(t *testing.T) {
	dir := fake(t, `[ "$TRASH_ENABLE_HOME_FALLBACK$1" = "$(/bin/cat "$HOME/want")" ] || exit 9
[ "$TRASH_PUT_FAKE_UID_FOR_TESTING" -gt 0 ] || exit 8
`+moves)
	t.Setenv("XDG_DATA_HOME", "")
	t.Setenv("TRASH_ENABLE_HOME_FALLBACK", "1")
	t.Setenv("TRASH_PUT_FAKE_UID_FOR_TESTING", "")
	home := os.Getenv("HOME")
	for want, flags := range map[string][]string{"0-vv": {"force"}, "1--home-fallback": {"force", "home-fallback"}} {
		write(t, filepath.Join(home, "want"), want)
		call := put(t, write(t, filepath.Join(dir, "note"), "note"), flags...)
		call.JSON = false
		var stdout bytes.Buffer
		call.Stdout = &stdout
		out := handlePut(t.Context(), call)
		if len(out.Errors) != 0 || !strings.Contains(stdout.String(), "Moved ") {
			t.Fatalf("%s: %+v %q", want, out, stdout.String())
		}
		if got := out.Data.(fields)["trash_folder"]; got != filepath.Join(home, ".local/share/Trash") {
			t.Fatalf("got %v", got)
		}
	}
}

func TestCancels(t *testing.T) {
	dir := fake(t, `: > "$HOME/started"; exec /bin/sleep 10`)
	note := write(t, filepath.Join(dir, "note"), "note")
	marker := filepath.Join(os.Getenv("HOME"), "started")
	for signal, want := range map[syscall.Signal]contract.Verdict{
		syscall.SIGINT:  {Lead: contract.Interrupted, Exit: contract.ExitInterrupted},
		syscall.SIGTERM: {Lead: contract.Terminated, Exit: contract.ExitTerminated},
	} {
		_ = os.Remove(marker)
		providertest.Cancels(t, registry(t), providertest.CancelCase{Marker: marker, Signal: signal, Want: want, Paths: []string{note}},
			func(ctx context.Context) contract.Outcome { return handlePut(ctx, put(t, note, "force")) })
	}
}

func TestOutputModes(t *testing.T) {
	dir := fake(t, "echo child-stdout-noise\n"+moves)
	note, absent := write(t, filepath.Join(dir, "note"), "note"), filepath.Join(dir, "absent")
	for _, tc := range []struct {
		name, path string
		flags      []string
	}{
		{"dry-run", note, []string{"dry-run"}},
		{"ignore-missing", absent, []string{"ignore-missing"}},
		{"trashed", note, []string{"force"}},
	} {
		t.Run("json-"+tc.name, func(t *testing.T) {
			var outBuf bytes.Buffer
			call := put(t, tc.path, tc.flags...)
			call.Stdout = &outBuf
			if out := handlePut(t.Context(), call); len(out.Errors) != 0 || outBuf.Len() != 0 {
				t.Fatalf("got %+v stdout=%q", out, outBuf.String())
			}
		})
	}
	hDir := fake(t, moves)
	hNote, hAbsent := write(t, filepath.Join(hDir, "note"), "note"), filepath.Join(hDir, "absent")
	for _, tc := range []struct {
		name, path, want string
		flags            []string
	}{
		{"dry-run", hNote, "Planned move of ", []string{"dry-run"}},
		{"ignore-missing", hAbsent, "does not exist.", []string{"ignore-missing"}},
		{"trashed", hNote, "Moved ", []string{"force"}},
	} {
		t.Run("human-"+tc.name, func(t *testing.T) {
			var outBuf bytes.Buffer
			call := put(t, tc.path, tc.flags...)
			call.JSON, call.Stdout = false, &outBuf
			if out := handlePut(t.Context(), call); len(out.Errors) != 0 || !strings.Contains(outBuf.String(), tc.want) {
				t.Fatalf("got %+v stdout=%q", out, outBuf.String())
			}
		})
	}
}

func TestDryRunPaths(t *testing.T) {
	t.Chdir(fake(t, "exit 9"))
	if err := os.MkdirAll("real/sub", 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("real/sub", "through"); err != nil {
		t.Fatal(err)
	}
	write(t, "x", "wrong")
	write(t, "real/x", "right")
	write(t, "-dash", "dash")
	for _, tc := range []struct{ path, file, want string }{
		{"-dash", "-dash", "dash"},
		{"through/../x", "real/x", "right"},
	} {
		out := handlePut(t.Context(), put(t, tc.path, "dry-run"))
		if len(out.Errors) != 0 {
			t.Fatalf("%q: %+v", tc.path, out)
		}
		d := out.Data.(fields)
		p, ok := d["pending_checks"].([]provider.PendingCheck)
		if d["kind"] != "file" || d["missing"] != false || d["dry_run"] != true ||
			d["confirmation_required"] != true || !ok || len(p) != 1 || p[0].ID != "trash.move" {
			t.Fatalf("%q: %+v", tc.path, d)
		}
		if got, err := os.ReadFile(tc.file); err != nil || string(got) != tc.want {
			t.Fatalf("%q: %q %v", tc.path, got, err)
		}
	}
	if got, err := os.ReadFile("x"); err != nil || string(got) != "wrong" {
		t.Fatalf("unrelated file changed: %q %v", got, err)
	}
}
