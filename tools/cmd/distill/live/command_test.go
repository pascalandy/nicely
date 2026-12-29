package live

import (
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
)

func TestExplicitOutput(t *testing.T) {
	positional := contract.Command{
		Path:  []string{"demo", "convert"},
		Args:  []contract.Arg{{Name: "input"}, {Name: "output"}},
		Flags: []contract.Flag{{Name: "level", Value: "level"}, {Name: "force", Shorthand: "f"}},
	}
	for _, tc := range []struct {
		name string
		args []string
		want string
		ok   bool
	}{
		{"ordinary", []string{"convert", "in", "out", "--json"}, "out", true},
		{"value flag before output", []string{"convert", "in", "--level", "9", "out", "--json"}, "out", true},
		{"value flag inline", []string{"convert", "in", "--level=9", "out", "--json"}, "out", true},
		{"after end of flags", []string{"convert", "in", "--", "out"}, "out", true},
		{"unrelated option is not output", []string{"convert", "in", "--force", "--json"}, "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := explicitOutput(positional, tc.args)
			if got != tc.want || ok != tc.ok {
				t.Fatalf("explicitOutput = %q, %v; want %q, %v", got, ok, tc.want, tc.ok)
			}
		})
	}
	flagged := contract.Command{Path: []string{"demo", "convert"}, Args: []contract.Arg{{Name: "input"}}, Flags: []contract.Flag{{Name: "output", Value: "path", Shorthand: "o"}}}
	for _, args := range [][]string{{"convert", "in", "--output", "out"}, {"convert", "in", "-oout"}, {"convert", "in", "-o=out"}} {
		if got, ok := explicitOutput(flagged, args); !ok || got != "out" {
			t.Errorf("explicitOutput(%q) = %q, %v", args, got, ok)
		}
	}
	args := []string{"convert", "in", "-o", "one", "--output=two"}
	if got, ok := explicitOutput(flagged, args); !ok || got != "two" {
		t.Fatalf("repeated output must use last value: %q, %v", got, ok)
	}
	flagged.Flags[0].Variadic = true
	if got, ok := explicitOutput(flagged, args); ok || got != "" {
		t.Fatalf("accepted ambiguous output: %q, %v", got, ok)
	}
}

func TestBooleanFlagLastValidValueWins(t *testing.T) {
	command := contract.Command{Path: []string{"demo", "write"}, Modes: contract.Modes{DryRun: true}, Flags: []contract.Flag{{Name: "force"}}}
	for _, tc := range []struct {
		args []string
		flag string
		want bool
	}{
		{[]string{"write", "--dry-run"}, "dry-run", true},
		{[]string{"write", "--dry-run", "--dry-run=false"}, "dry-run", false},
		{[]string{"write", "--dry-run=false", "--dry-run"}, "dry-run", true},
		{[]string{"write", "--dry-run="}, "dry-run", false},
		{[]string{"write", "--dry-run", "--dry-run="}, "dry-run", true},
		{[]string{"write", "--force", "--force=false"}, "force", false},
		{[]string{"write", "--force=false", "--force"}, "force", true},
	} {
		if got := booleanFlag(command, tc.args, tc.flag); got != tc.want {
			t.Errorf("booleanFlag(%q) = %v, want %v", tc.args, got, tc.want)
		}
	}
}

func TestOutputFileMatchesExplicitOutput(t *testing.T) {
	for _, tc := range []struct {
		output, file string
		multiple     bool
		want         bool
	}{
		{"out.gz", "out.gz", false, true},
		{"./out.gz", "out.gz", false, true},
		{"out.gz", "sample.txt", false, false},
		{"out.gz", "out-wrong.gz", false, false},
		{"out.gz", "out-001.gz", false, false},
		{"out.gz", "out.gz.001", false, false},
		{"out.gz", "out-part.gz", true, true},
		{"out.gif", "out-001.gif", true, true},
		{"parts.7z", "parts.7z.001", true, true},
		{"part%3n.wav", "part001.wav", true, true},
		{"part%3n.wav", "part01.wav", true, false},
	} {
		if got := outputFile(tc.output, tc.file, tc.multiple); got != tc.want {
			t.Errorf("outputFile(%q, %q) = %v, want %v", tc.output, tc.file, got, tc.want)
		}
	}
}
