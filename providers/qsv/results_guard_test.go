package qsv

import (
	"strings"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestResultsGuard(t *testing.T) {
	items := []string{"Dictionary", "Description", "Tags"}
	providertest.RequiresAll(t, Provider, "qsv describegpt forget", items, func(t *testing.T, results []string) providertest.FileCase {
		t.Setenv("HOME", t.TempDir())
		dir := t.TempDir()
		var lines []string
		for _, phase := range results {
			lines = append(lines, "echo 'No cached "+phase+" answer found' >&2")
		}
		fakeQSV(t, strings.Join(lines, "\n")+"\nexit 0")
		c := provider.Call{Path: "qsv describegpt forget", Args: []string{put(t, dir, "in.csv", "a\n1\n"), "all"}, Flags: map[string]string{"force": "true"}, Printer: testPrinter(t)}
		return providertest.FileCase{Call: c, Protected: []string{dir}}
	})
}

func TestForgetRejectsRepeatedAndWrongPhases(t *testing.T) {
	for _, report := range []string{"No cached Description answer found", "No cached Tags answer found\nNo cached Tags answer found"} {
		t.Setenv("HOME", t.TempDir())
		fakeQSV(t, "echo '"+report+"' >&2")
		input := put(t, t.TempDir(), "in.csv", "a\n1\n")
		out := run(t, "describegpt forget", []string{input, "tags"}, map[string]string{"dry-run": "true"})
		if got := registry(t).Decide(out); got.Lead != contract.Runtime {
			t.Fatalf("unexpected verdict: %+v", got)
		}
	}
}
