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
p="$o"; e=""
while [ -n "$p" ]; do
	c="${p%"${p#?}"}"; p="${p#?}"
	case "$c" in
		[A-Za-z0-9._~/-]) e="$e$c" ;;
		*) e="$e$(printf '%%%02X' "'$c")" ;;
	esac
done
printf '[Trash Info]\nPath=%s\nDeletionDate=2026-12-25T00:00:00\n' "$e" > "$t/info/$b.trashinfo"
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
		if !tc.moved {
			if v := registry(t).Decide(out); v != want {
				t.Fatalf("%q: got %+v", tc.answer, v)
			}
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
	write(t, "trash-put: .trashinfo created as note", "marker")
	write(t, "foo\ntrash-put: .trashinfo created as bar", "multiline")
	write(t, "a + b % 100", "encoded")
	for _, tc := range []struct{ path, gone, kind string }{
		{"through/../x", "real/x", "file"},
		{"-dash", "-dash", "file"},
		{"two\nlines", "two\nlines", "file"},
		{"trash-put: .trashinfo created as note", "trash-put: .trashinfo created as note", "file"},
		{"foo\ntrash-put: .trashinfo created as bar", "foo\ntrash-put: .trashinfo created as bar", "file"},
		{"a + b % 100", "a + b % 100", "file"},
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

func TestNewlineTrashFolder(t *testing.T) {
	dir := fake(t, moves)
	data := filepath.Join(filepath.Dir(dir), "my\ndata")
	t.Setenv("XDG_DATA_HOME", data)
	note := write(t, filepath.Join(dir, "note"), "hello")

	dry := handlePut(t.Context(), put(t, note, "dry-run"))
	if len(dry.Errors) != 0 {
		t.Fatalf("dry-run failed: %+v", dry)
	}
	if d := dry.Data.(fields); d["dry_run"] != true || d["missing"] != false || d["kind"] != "file" || d["confirmation_required"] != true {
		t.Fatalf("unexpected dry-run data: %+v", d)
	}
	if _, err := os.Lstat(note); err != nil {
		t.Fatalf("dry-run removed source: %v", err)
	}

	out := handlePut(t.Context(), put(t, note, "force"))
	if len(out.Errors) != 0 {
		t.Fatalf("confirmed move failed: %+v", out)
	}
	wantFolder := filepath.Join(data, "Trash")
	wantPath := filepath.Join(wantFolder, "files", "note")
	wantRecord := filepath.Join(wantFolder, "info", "note.trashinfo")
	d := out.Data.(fields)
	if d["trashed"] != true || d["trash_folder"] != wantFolder || d["trashed_path"] != wantPath || d["record_path"] != wantRecord {
		t.Fatalf("got %+v, want folder=%q path=%q record=%q", d, wantFolder, wantPath, wantRecord)
	}
	if _, err := os.Lstat(note); err == nil {
		t.Fatalf("source still exists")
	}
	if got, err := os.ReadFile(wantPath); err != nil || string(got) != "hello" {
		t.Fatalf("trashed content: %q %v", got, err)
	}
	if _, err := os.Lstat(wantRecord); err != nil {
		t.Fatalf("missing record: %v", err)
	}
}
