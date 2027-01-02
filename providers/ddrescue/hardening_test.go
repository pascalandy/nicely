package ddrescue

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/sdk/command"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/spf13/cobra"
)

func executeManifestCLI(t *testing.T, args ...string) error {
	t.Helper()
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	p := testPrinter(t)
	root := &cobra.Command{Use: "ncly", SilenceErrors: true, SilenceUsage: true}
	command.AddGlobalFlags(root, p)
	command.AddManifest(root, p, p, m, func(contract.Command) func(*cobra.Command, []string) error {
		return func(*cobra.Command, []string) error { return nil }
	})
	root.SetArgs(append([]string{"ddrescue"}, args...))
	return root.Execute()
}

func assertUsageInvalid(t *testing.T, want string, args ...string) string {
	t.Helper()
	err := executeManifestCLI(t, args...)
	var fail *command.Failure
	if !errors.As(err, &fail) || len(fail.Outcome.Errors) != 1 {
		t.Fatalf("%v: expected command failure, got %v", args, err)
	}
	got := fail.Outcome.Errors[0]
	if got.Code != contract.UsageInvalid || !strings.Contains(got.Message, want) {
		t.Fatalf("%v: got %+v, want %q", args, got, want)
	}
	return got.Message
}

func TestFlagBoundsUsageInvalid(t *testing.T) {
	// position: minimum 0
	posLow := assertUsageInvalid(t, "at least 0", "copy", "in.img", "out.img", "out.map", "--position", "-1")
	posType := assertUsageInvalid(t, "Expected type integer", "copy", "in.img", "out.img", "out.map", "--position", "start")
	if posLow == posType {
		t.Fatalf("expected distinct range vs type diagnostics for --position: %q", posLow)
	}

	// size: minimum 1
	sizeLow := assertUsageInvalid(t, "at least 1", "copy", "in.img", "out.img", "out.map", "--size", "0")
	sizeType := assertUsageInvalid(t, "Expected type integer", "copy", "in.img", "out.img", "out.map", "--size", "all")
	if sizeLow == sizeType {
		t.Fatalf("expected distinct range vs type diagnostics for --size: %q", sizeLow)
	}

	// output-position: minimum 0, maximum 1000000000000
	outLow := assertUsageInvalid(t, "between 0 and 1000000000000", "copy", "in.img", "out.img", "out.map", "--output-position", "-1")
	outHigh := assertUsageInvalid(t, "between 0 and 1000000000000", "copy", "in.img", "out.img", "out.map", "--output-position", "1000000000001")
	outType := assertUsageInvalid(t, "Expected type integer", "copy", "in.img", "out.img", "out.map", "--output-position", "end")
	if outLow == outType || outHigh == outType {
		t.Fatalf("expected distinct range vs type diagnostics for --output-position")
	}

	// retries: minimum 0, maximum 10
	retLow := assertUsageInvalid(t, "between 0 and 10", "resume", "in.img", "out.img", "out.map", "--retries", "-1")
	retHigh := assertUsageInvalid(t, "between 0 and 10", "resume", "in.img", "out.img", "out.map", "--retries", "11")
	retType := assertUsageInvalid(t, "Expected type integer", "resume", "in.img", "out.img", "out.map", "--retries", "many")
	if retLow == retType || retHigh == retType {
		t.Fatalf("expected distinct range vs type diagnostics for --retries")
	}

	// Other commands also enforce manifest bounds before handler execution.
	assertUsageInvalid(t, "at least 0", "generate", "in.img", "part.img", "out.map", "--position", "-1")
	assertUsageInvalid(t, "at least 1", "fill", "img", "m.map", "mark", "out.img", "--status", "bad", "--size", "0")
	assertUsageInvalid(t, "between 0 and 1000000000000", "copy-within", "in.img", "out.img", "--output-position", "1000000000001")

	// Valid boundary values pass manifest validation.
	for _, args := range [][]string{
		{"copy", "in.img", "out.img", "out.map", "--position", "0", "--size", "1", "--output-position", "0"},
		{"copy", "in.img", "out.img", "out.map", "--output-position", "1000000000000"},
		{"resume", "in.img", "out.img", "out.map", "--retries", "0"},
		{"resume", "in.img", "out.img", "out.map", "--retries", "10"},
		{"copy-within", "in.img", "out.img", "--position", "0", "--size", "1", "--output-position", "1000000000000"},
	} {
		if err := executeManifestCLI(t, args...); err != nil {
			t.Fatalf("%v unexpectedly failed: %v", args, err)
		}
	}
}

func TestRescueDryRunPendingChecks(t *testing.T) {
	for _, command := range []string{"copy in new new.map", "simulate in half.map new new.map", "resume in half half.map"} {
		t.Run(command, func(t *testing.T) {
			folder(t)
			fake(t, "1.30", "exit 1")
			c := call(t, command, flags{"dry-run": "true", "force": "true"})
			out := run(t, c)
			if len(out.Errors) != 0 {
				t.Fatalf("unexpected dry-run errors: %+v", out.Errors)
			}
			checks := out.Data.(fields)["pending_checks"].([]provider.PendingCheck)
			found := false
			for _, check := range checks {
				if check.ID == "rescue.readability" && check.Message != "" {
					found = true
				}
			}
			if !found {
				t.Fatalf("expected rescue.readability in pending_checks, got %+v", checks)
			}
		})
	}
}

func TestStderrOnExitZeroRejected(t *testing.T) {
	for _, tc := range []struct {
		command string
		flags   flags
		body    string
	}{
		{"copy in new new.map", nil, allGood + "; echo 'ddrescue: Nothing to do; domain is empty.' >&2"},
		{"resume in half half.map", flags{"force": "true"}, "/usr/bin/tail -c 512 \"$in\" >> \"$out\"; printf '" + head + "0x0 0x400 +\\n' > \"$map\"; echo 'warning on stderr' >&2"},
		{"simulate in half.map new new.map", nil, badTail + "; echo 'unexpected diagnostic' >&2"},
		{"generate in zeros new.map", nil, onlyMap + "; echo 'unexpected diagnostic' >&2"},
		{"fill zeros half.map mark new", flags{"status": "bad"}, markTail + "; echo 'unexpected diagnostic' >&2"},
		{"copy-within in new", flags{"position": "512", "output-position": "1024", "size": "512"}, "/usr/bin/tail -c 512 \"$in\" > \"$out.x\"; /bin/cat \"$out.x\" >> \"$out\"; echo 'unexpected diagnostic' >&2"},
	} {
		t.Run(tc.command, func(t *testing.T) {
			dir := folder(t)
			fake(t, "1.30", tc.body)
			before := snapshot(t, dir)
			v := registry(t).Decide(run(t, call(t, tc.command, tc.flags)))
			if v.Lead != contract.Runtime || v.Exit != contract.ExitRuntime {
				t.Fatalf("got %+v, want RUNTIME exit 1", v)
			}
			after := snapshot(t, dir)
			if len(after) != len(before) {
				t.Fatalf("files changed count: before %d, after %d", len(before), len(after))
			}
			for path, content := range before {
				if after[path] != content {
					t.Errorf("%s was modified", path)
				}
			}
		})
	}
}

func TestJSONModeCleanStdout(t *testing.T) {
	for _, tc := range calls {
		for _, dry := range []bool{true, false} {
			folder(t)
			fake(t, "1.30", tc.body)
			var stdout bytes.Buffer
			c := call(t, tc.command, tc.flags)
			c.JSON, c.Stdout = true, &stdout
			if dry {
				c.Flags["dry-run"] = "true"
			}
			if out := run(t, c); len(out.Errors) != 0 {
				t.Fatalf("%s dry=%v: %+v", tc.command, dry, out)
			}
			if stdout.Len() != 0 {
				t.Errorf("%s dry=%v: JSON mode wrote stdout %q", tc.command, dry, stdout.String())
			}
		}
	}
	// Missing parent + ".." fails in both dry-run and run without creating files.
	for _, dry := range []string{"true", "false"} {
		dir := folder(t)
		fake(t, "1.30", allGood)
		before := snapshot(t, dir)
		c := call(t, "copy", flags{"dry-run": dry})
		c.Args = []string{"missing/../in", "new", "new.map"}
		v := registry(t).Decide(run(t, c))
		if v.Lead != "DDRESCUE_FILE_NOT_FOUND" || v.Exit != contract.ExitUsage {
			t.Fatalf("dry=%s: got %+v", dry, v)
		}
		if len(snapshot(t, dir)) != len(before) {
			t.Fatalf("dry=%s: directory changed", dry)
		}
	}
}

func TestMapBoundaryAcceptance(t *testing.T) {
	// GNU ddrescue 1.30 accepts ASCII whitespace (tab, CR, VT, FF) and signed 32-bit pass 2147483647.
	for _, content := range []string{
		"0 + 2147483647\n0 512 +\n512 512 -\n",
		"\t# tabbed header\r\n0\t+\t1\r\n0\t512\t+\r\n512\v512\f-\r\n",
	} {
		for _, command := range []string{"resume in half boundary.map", "simulate in boundary.map new new.map", "fill zeros boundary.map mark new", "copy in new new.map"} {
			folder(t)
			write(t, "boundary.map", content)
			fake(t, "1.30", "echo reached >&2; exit 1")
			c := call(t, command, flags{"force": "true", "status": "bad", "dry-run": "true"})
			if strings.HasPrefix(command, "copy") {
				c.Flags["domain"] = "boundary.map"
			}
			if out := run(t, c); len(out.Errors) != 0 {
				t.Fatalf("%s on %q: unexpected dry-run errors: %+v", command, content, out.Errors)
			}
		}
	}
}
