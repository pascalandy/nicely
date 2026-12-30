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
		{"garbage date", []string{"[Trash Info]", "Path=$e", "DeletionDate=garbage"}},
		{"out of range date", []string{"[Trash Info]", "Path=$e", "DeletionDate=2026-13-45T99:99:99"}},
		{"date without time", []string{"[Trash Info]", "Path=$e", "DeletionDate=2026-12-25"}},
		{"bad percent escape", []string{"[Trash Info]", "Path=/tmp/%ZZ", "DeletionDate=2026-12-25T00:00:00"}},
		{"truncated percent escape", []string{"[Trash Info]", "Path=/tmp/%2", "DeletionDate=2026-12-25T00:00:00"}},
		{"mismatched absolute path", []string{"[Trash Info]", "Path=/wrong", "DeletionDate=2026-12-25T00:00:00"}},
		{"relative path in home trash", []string{"[Trash Info]", "Path=note", "DeletionDate=2026-12-25T00:00:00"}},
		{"duplicate path", []string{"[Trash Info]", "Path=$e", "Path=$e", "DeletionDate=2026-12-25T00:00:00"}},
		{"duplicate date", []string{"[Trash Info]", "Path=$e", "DeletionDate=2026-12-25T00:00:00", "DeletionDate=2026-12-25T00:00:00"}},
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
