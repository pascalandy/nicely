package trashcli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/providers/trashcli/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestRefusalsBeforeTheMove(t *testing.T) {
	dir := fake(t, "exit 9")
	note := write(t, filepath.Join(dir, "note.txt"), "note")
	folder := filepath.Join(dir, "folder")
	readOnly := filepath.Join(dir, "read-only")
	for _, path := range []string{folder, readOnly} {
		if err := os.Mkdir(path, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	inside := write(t, filepath.Join(readOnly, "kept"), "kept")
	if err := os.Chmod(readOnly, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(readOnly, 0o700) })
	data := os.Getenv("XDG_DATA_HOME")
	for _, path := range []string{filepath.Join(data, "Trash/info"), filepath.Join(data, "Trash/files"), filepath.Join(dir, ".Trash-1000/info")} {
		if err := os.MkdirAll(path, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	record := write(t, filepath.Join(data, "Trash/info/a.trashinfo"), "a")
	usage := contract.ExitUsage
	for _, tc := range []struct {
		name, path string
		flags      []string
		code       contract.Code
	}{
		{"missing", filepath.Join(dir, "absent"), nil, client.CodeFileNotFound},
		{"missing parent", dir + "/absent/../note.txt", nil, client.CodeFileNotFound},
		{"file as parent", note + "/x", nil, client.CodeFileNotFound},
		{"empty", "", nil, contract.UsageInvalid},
		{"not UTF-8", dir + "/bad\xff", nil, contract.UsageInvalid},
		{"dot", folder + "/.", nil, contract.UsageInvalid},
		{"dot dot", folder + "/..", nil, contract.UsageInvalid},
		{"file with a slash", note + "/", nil, contract.UsageInvalid},
		{"folder with the fallback", folder, []string{"home-fallback"}, contract.UsageInvalid},
		{"root", "/", nil, client.CodeProtectedPath},
		{"holds the home", filepath.Dir(dir), nil, client.CodeProtectedPath},
		{"home", os.Getenv("HOME"), nil, client.CodeProtectedPath},
		{"holds the trash", data, nil, client.CodeProtectedPath},
		{"home trash", filepath.Join(data, "Trash"), nil, client.CodeProtectedPath},
		{"records of the trash", filepath.Join(data, "Trash/info"), nil, client.CodeProtectedPath},
		{"file in the trash", record, nil, client.CodeProtectedPath},
		{"trash of a volume", filepath.Join(dir, ".Trash-1000"), nil, client.CodeProtectedPath},
		{"in the trash of a volume", filepath.Join(dir, ".Trash-1000/info"), nil, client.CodeProtectedPath},
		{"read-only parent", inside, nil, client.CodePermissionDenied},
		{"read-only folder", readOnly, nil, client.CodePermissionDenied},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if os.Geteuid() == 0 && tc.code == client.CodePermissionDenied {
				t.Fatal("run this test without root")
			}
			call := put(t, tc.path, append(tc.flags, "force")...)
			providertest.Refuses(t, Provider, call, contract.Verdict{Lead: tc.code, Exit: usage}, dir)
		})
	}
}

func TestBlockedTrash(t *testing.T) {
	dir := fake(t, "exit 9")
	info := filepath.Join(os.Getenv("XDG_DATA_HOME"), "Trash/info")
	if err := os.MkdirAll(info, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(info, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(info, 0o700) })
	call := put(t, write(t, filepath.Join(dir, "note"), "note"), "force")
	providertest.Refuses(t, Provider, call, contract.Verdict{Lead: client.CodePermissionDenied, Exit: contract.ExitUsage}, dir)
	if out := handlePut(t.Context(), call); !strings.Contains(out.Errors[0].Message, "Trash/info") {
		t.Fatalf("%+v", out)
	}
}

// TestLinkToTheTrash proves that a link on the way to the home trash stays.
func TestLinkToTheTrash(t *testing.T) {
	dir := fake(t, "exit 9")
	root := filepath.Dir(dir)
	for _, path := range []string{"real/Trash/info", "far"} {
		if err := os.MkdirAll(filepath.Join(root, path), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	for link, target := range map[string]string{"far/Trash": "real/Trash", "linked": "far"} {
		if err := os.Symlink(filepath.Join(root, target), filepath.Join(root, link)); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("XDG_DATA_HOME", filepath.Join(root, "linked"))
	for _, path := range []string{"linked", "linked/Trash", "far/Trash", "far", "real/Trash", "real"} {
		call := put(t, filepath.Join(root, path), "force")
		providertest.Refuses(t, Provider, call, contract.Verdict{Lead: client.CodeProtectedPath, Exit: contract.ExitUsage}, dir)
	}
}

func TestFailedFallback(t *testing.T) {
	dir := fake(t, `echo "trash-put:  because trash dir and file to be trashed are not in the same volume, x" >&2; exit 74`)
	call := put(t, write(t, filepath.Join(dir, "note"), "note"), "force", "home-fallback")
	want := contract.Verdict{Lead: contract.Runtime, Exit: contract.ExitRuntime}
	if v := registry(t).Decide(handlePut(t.Context(), call)); v != want {
		t.Fatalf("got %+v", v)
	}
}

func TestFailuresOfTheProgram(t *testing.T) {
	volumes := `echo "trash-put:  because trash dir and file to be trashed are not in the same volume, x" >&2; `
	moved := `echo "trash-put:  because failed to move x: Permission denied" >&2; `
	for _, tc := range []struct {
		name, file, body string
		code             contract.Code
		exit             contract.ExitCode
	}{
		{"no trash folder", "note", volumes + "exit 74", client.CodeNoTrashFolder, contract.ExitUsage},
		{"failed move", "note", volumes + moved + "exit 74", contract.Runtime, contract.ExitRuntime},
		{"vanished", "note", "echo \"trash-put: cannot trash non existent 'x'\" >&2; exit 74", client.CodeFileNotFound, contract.ExitUsage},
		{"name of a rule", "cannot trash non existent", `for o; do :; done; echo "trash-put: boom $o" >&2; exit 74`, contract.Runtime, contract.ExitRuntime},
		{"crash", "note", volumes + "exit 1", contract.Runtime, contract.ExitRuntime},
		{"silent success", "note", "exit 0", contract.Runtime, contract.ExitRuntime},
		{"report without a move", "note", strings.Replace(moves, "/bin/mv", "/bin/cp", 1), contract.Runtime, contract.ExitRuntime},
		{"cut copy", "note", strings.Replace(moves, `printf '[`, `printf n > "$t/files/$b"; printf '[`, 1), contract.Runtime, contract.ExitRuntime},
		{"empty record", "note", moves + `; : > "$t/info/$b.trashinfo"`, contract.Runtime, contract.ExitRuntime},
		{"empty record path", "note", moves + `; printf '[Trash Info]\nPath=\nDeletionDate=2026-12-25T00:00:00\n' > "$t/info/$b.trashinfo"`, contract.Runtime, contract.ExitRuntime},
		{"missing deletion date", "note", moves + `; printf '[Trash Info]\nPath=/x\n' > "$t/info/$b.trashinfo"`, contract.Runtime, contract.ExitRuntime},
		{"empty deletion date", "note", moves + `; printf '[Trash Info]\nPath=/x\nDeletionDate=\n' > "$t/info/$b.trashinfo"`, contract.Runtime, contract.ExitRuntime},
		{"trailing stderr line", "note", moves + `; echo "extra" >&2`, contract.Runtime, contract.ExitRuntime},
		{"relative trash folder", "note", strings.Replace(moves, `"$XDG_DATA_HOME/Trash"`, `"rel/Trash"`, 1), contract.Runtime, contract.ExitRuntime},
		{"non-trashinfo record", "note", strings.ReplaceAll(moves, ".trashinfo", ".txt"), contract.Runtime, contract.ExitRuntime},
		{"empty trash basename", "note", strings.ReplaceAll(moves, "$b.trashinfo", ".trashinfo"), contract.Runtime, contract.ExitRuntime},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := fake(t, tc.body)
			t.Chdir(dir)
			call := put(t, write(t, filepath.Join(dir, tc.file), "note"), "force")
			if v := registry(t).Decide(handlePut(t.Context(), call)); v.Lead != tc.code || v.Exit != tc.exit {
				t.Fatalf("got %+v", v)
			}
		})
	}
}

func TestMissingProgram(t *testing.T) {
	dir := fake(t, "")
	call := put(t, write(t, filepath.Join(dir, "note"), "note"), "force")
	providertest.Refuses(t, Provider, call, contract.Verdict{Lead: contract.PrereqMissing, Exit: contract.ExitHuman}, dir)
}

func TestLastTrashedLineWins(t *testing.T) {
	prefix := `for o; do :; done
printf "trash-put: .trashinfo created as /fake/info/note.trashinfo.\ntrash-put: '%s' trashed in /fake\n" "$o" >&2
`
	dir := fake(t, prefix+moves)
	out := handlePut(t.Context(), put(t, write(t, filepath.Join(dir, "note"), "note"), "force"))
	if len(out.Errors) != 0 {
		t.Fatalf("unexpected error: %+v", out)
	}
	if got := out.Data.(fields)["trash_folder"]; got != filepath.Join(os.Getenv("XDG_DATA_HOME"), "Trash") {
		t.Fatalf("got trash_folder %v", got)
	}
}

func TestRefusalJSONStdoutSilent(t *testing.T) {
	dir := fake(t, moves)
	note, absent, reg := write(t, filepath.Join(dir, "note"), "note"), filepath.Join(dir, "absent"), registry(t)
	for _, tc := range []struct {
		name, path string
		flags      []string
		code       contract.Code
	}{
		{"file-not-found", absent, []string{"force"}, client.CodeFileNotFound},
		{"confirmation-required", note, nil, contract.ConfirmationRequired},
		{"usage-invalid", ".", []string{"force"}, contract.UsageInvalid},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var outBuf bytes.Buffer
			call := put(t, tc.path, tc.flags...)
			call.Stdout = &outBuf
			want := contract.Verdict{Lead: tc.code, Exit: contract.ExitUsage}
			if v := reg.Decide(handlePut(t.Context(), call)); v != want || outBuf.Len() != 0 {
				t.Fatalf("got %+v stdout=%q", v, outBuf.String())
			}
		})
	}
	t.Run("prereq-missing", func(t *testing.T) {
		var outBuf bytes.Buffer
		call := put(t, write(t, filepath.Join(fake(t, ""), "note"), "note"), "force")
		call.Stdout = &outBuf
		want := contract.Verdict{Lead: contract.PrereqMissing, Exit: contract.ExitHuman}
		if v := reg.Decide(handlePut(t.Context(), call)); v != want || outBuf.Len() != 0 {
			t.Fatalf("got %+v stdout=%q", v, outBuf.String())
		}
	})
}
