package trashcli

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
)

func TestMalformedRecordsFailRuntime(t *testing.T) {
	want := contract.Verdict{Lead: contract.Runtime, Exit: contract.ExitRuntime}
	for _, tc := range []struct {
		name  string
		lines []string
	}{
		{"missing header", []string{"Path=$e", "DeletionDate=2026-12-25T00:00:00"}},
		{"missing path", []string{"[Trash Info]", "DeletionDate=2026-12-25T00:00:00"}},
		{"empty path", []string{"[Trash Info]", "Path=", "DeletionDate=2026-12-25T00:00:00"}},
		{"missing deletion date", []string{"[Trash Info]", "Path=$e"}},
		{"garbage date", []string{"[Trash Info]", "Path=$e", "DeletionDate=garbage"}},
		{"out of range date", []string{"[Trash Info]", "Path=$e", "DeletionDate=2026-13-45T99:99:99"}},
		{"date without time", []string{"[Trash Info]", "Path=$e", "DeletionDate=2026-12-25"}},
		{"date trailing timezone", []string{"[Trash Info]", "Path=$e", "DeletionDate=2026-12-25T00:00:00Z"}},
		{"bad percent escape", []string{"[Trash Info]", "Path=/tmp/%ZZ", "DeletionDate=2026-12-25T00:00:00"}},
		{"truncated percent escape", []string{"[Trash Info]", "Path=/tmp/%2", "DeletionDate=2026-12-25T00:00:00"}},
		{"mismatched absolute path", []string{"[Trash Info]", "Path=/wrong", "DeletionDate=2026-12-25T00:00:00"}},
		{"relative path in home trash", []string{"[Trash Info]", "Path=note", "DeletionDate=2026-12-25T00:00:00"}},
		{"duplicate path", []string{"[Trash Info]", "Path=$e", "Path=$e", "DeletionDate=2026-12-25T00:00:00"}},
		{"duplicate date", []string{"[Trash Info]", "Path=$e", "DeletionDate=2026-12-25T00:00:00", "DeletionDate=2026-12-25T00:00:00"}},
		{"unexpected line", []string{"[Trash Info]", "Path=$e", "Extra=1", "DeletionDate=2026-12-25T00:00:00"}},
		{"blank line", []string{"[Trash Info]", "Path=$e", "", "DeletionDate=2026-12-25T00:00:00"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var args []string
			for _, line := range tc.lines {
				args = append(args, `"`+line+`"`)
			}
			body := moves + `; printf '%s\n' ` + strings.Join(args, " ") + ` > "$t/info/$b.trashinfo"`
			dir := fake(t, body)
			call := put(t, write(t, filepath.Join(dir, "note"), "note"), "force")
			if v := registry(t).Decide(handlePut(t.Context(), call)); v != want {
				t.Fatalf("got %+v", v)
			}
		})
	}
}

func TestVolumeRelativeRecords(t *testing.T) {
	volMoves := `for o; do :; done
v="${o%/*}/.Trash-1000"; b="${o##*/}"
/bin/mkdir -p "$v/files" "$v/info"
/bin/mv "$o" "$v/files/$b"
printf '[Trash Info]\nPath=%s\nDeletionDate=2026-12-25T00:00:00\n' "$REC_PATH" > "$v/info/$b.trashinfo"
printf "trash-put: .trashinfo created as %s.\ntrash-put: '%s' trashed in %s\n" "$v/info/$b.trashinfo" "$o" "$v" >&2`

	t.Run("valid volume relative path", func(t *testing.T) {
		dir := fake(t, strings.ReplaceAll(volMoves, "$REC_PATH", "note"))
		out := handlePut(t.Context(), put(t, write(t, filepath.Join(dir, "note"), "note"), "force"))
		if len(out.Errors) != 0 {
			t.Fatalf("unexpected error: %+v", out)
		}
	})

	want := contract.Verdict{Lead: contract.Runtime, Exit: contract.ExitRuntime}
	for _, tc := range []struct {
		name, recPath string
	}{
		{"mismatched volume-relative path", "wrong"},
		{"upward traversal", "../work/note"},
		{"dot segment", "./note"},
		{"empty segment", "sub//note"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := fake(t, strings.ReplaceAll(volMoves, "$REC_PATH", tc.recPath))
			call := put(t, write(t, filepath.Join(dir, "note"), "note"), "force")
			if v := registry(t).Decide(handlePut(t.Context(), call)); v != want {
				t.Fatalf("got %+v", v)
			}
		})
	}
}

func TestMalformedReportsFailRuntime(t *testing.T) {
	want := contract.Verdict{Lead: contract.Runtime, Exit: contract.ExitRuntime}
	for _, tc := range []struct {
		name, body string
	}{
		{"double trailing newline", moves + `; printf '\n' >&2`},
		{"dot trash basename", strings.ReplaceAll(moves, "$b.trashinfo", "..trashinfo")},
		{"dot dot trash basename", strings.ReplaceAll(moves, "$b.trashinfo", "...trashinfo")},
		{"unanchored marker", strings.Replace(moves, "trash-put: .trashinfo created as ", "noise trash-put: .trashinfo created as ", 1)},
		{"nested slash in record base", strings.Replace(moves, `"$t/info/$b.trashinfo" "$o"`, `"$t/info/sub/$b.trashinfo" "$o"`, 1)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := fake(t, tc.body)
			call := put(t, write(t, filepath.Join(dir, "note"), "note"), "force")
			if v := registry(t).Decide(handlePut(t.Context(), call)); v != want {
				t.Fatalf("got %+v", v)
			}
		})
	}
}
