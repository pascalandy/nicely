package trafilatura

import (
	"bytes"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/providers/trafilatura/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

const commentsOnly = `if [ "$1" = --json ]; then echo '{"text":"","comments":"reply"}'; else echo reply; fi`

func snapshotDir(t *testing.T, dir string) map[string]string {
	t.Helper()
	snap := map[string]string{}
	if dir == "" {
		return snap
	}
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		entry := d.Type().String() + ":" + info.Mode().String()
		if d.Type().IsRegular() && info.Mode().Perm()&0o400 != 0 {
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			entry += ":" + string(data)
		}
		snap[rel] = entry
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return snap
}

// assertRefusal checks a read-only refusal in both JSON and human modes.
// It verifies the verdict, NoEffect, nil Data, silent stdout, message, hint, and unchanged files.
func assertRefusal(t *testing.T, call provider.Call, want contract.Verdict, protectedDir string) contract.Outcome {
	t.Helper()
	reg := registry(t)
	var last contract.Outcome
	for _, machine := range []bool{false, true} {
		before := snapshotDir(t, protectedDir)
		var stdout bytes.Buffer
		c := call
		c.Flags = maps.Clone(call.Flags)
		c.JSON = machine
		c.Printer = testPrinter(t)
		c.Stdout = &stdout
		if c.Stdin == nil {
			c.Stdin = strings.NewReader("<p>sample</p>")
		}
		out := extract(t.Context(), c)
		last = out
		ans := reg.Finish(out, func(code contract.Code) contract.Problem { return contract.Problem{Code: code} })
		if ans.Verdict != want {
			t.Fatalf("machine=%v got verdict %+v, want %+v (errors=%+v)", machine, ans.Verdict, want, out.Errors)
		}
		if out.Effect != contract.NoEffect {
			t.Fatalf("machine=%v unexpected effect %d", machine, out.Effect)
		}
		if out.Data != nil {
			t.Fatalf("machine=%v refusal carried Data=%+v", machine, out.Data)
		}
		if stdout.Len() != 0 {
			t.Fatalf("machine=%v refusal wrote stdout: %q", machine, stdout.String())
		}
		if len(out.Errors) == 0 || out.Errors[0].Message == "" || out.Errors[0].Hint == "" {
			t.Fatalf("machine=%v missing message or hint: %+v", machine, out.Errors)
		}
		after := snapshotDir(t, protectedDir)
		if !maps.Equal(before, after) {
			t.Fatalf("machine=%v changed protected dir %s", machine, protectedDir)
		}
	}
	return last
}

func TestRefusals(t *testing.T) {
	for _, tc := range []struct {
		name, body, format string
		flags              map[string]string
		args               []string
		code               contract.Code
		exit               contract.ExitCode
	}{
		{"missing-program", "", "", nil, nil, contract.PrereqMissing, contract.ExitHuman},
		{"input-missing", "exit 0", "", nil, []string{"absent"}, client.CodeInput, contract.ExitUsage},
		{"empty-stdout", "exit 0", "", nil, nil, client.CodeEmpty, contract.ExitUsage},
		{"blank-stdout", "echo '   '", "", nil, nil, client.CodeEmpty, contract.ExitUsage},
		{"empty-json", `echo '{"text":" "}'`, "json", nil, nil, client.CodeEmpty, contract.ExitUsage},
		{"invalid-format", "exit 4", "pdf", nil, nil, contract.UsageInvalid, contract.ExitUsage},
		{"invalid-language", "exit 4", "text", map[string]string{"target-language": "fr-FR"}, nil, contract.UsageInvalid, contract.ExitUsage},
		{"conflict-precision-recall", "exit 4", "", map[string]string{"precision": "true", "recall": "true"}, nil, contract.UsageInvalid, contract.ExitUsage},
		{"missing-arg", "exit 4", "", nil, []string{}, contract.UsageInvalid, contract.ExitUsage},
		{"extra-arg", "exit 4", "", nil, []string{"a.html", "b.html"}, contract.UsageInvalid, contract.ExitUsage},
		{"empty-xml", "echo '<doc><main/><comments>comment</comments></doc>'", "xml", nil, nil, client.CodeEmpty, contract.ExitUsage},
		{"empty-tei", `echo '<TEI><text><body><div type="entry"/><div type="comments">comment</div></body></text></TEI>'`, "xmltei", nil, nil, client.CodeEmpty, contract.ExitUsage},
		{"empty-html", `echo '<html><body><section class="comments">comment</section></body></html>'`, "html", nil, nil, client.CodeEmpty, contract.ExitUsage},
		{"empty-csv", "echo '" + csvRow("null") + "'", "csv", nil, nil, client.CodeEmpty, contract.ExitUsage},
		{"comments-text", commentsOnly, "text", nil, nil, client.CodeEmpty, contract.ExitUsage},
		{"comments-markdown", commentsOnly, "markdown", nil, nil, client.CodeEmpty, contract.ExitUsage},
		{"missing-body-xml", "echo '<doc/>'", "xml", nil, nil, contract.Runtime, contract.ExitRuntime},
		{"missing-body-tei", "echo '<TEI/>'", "xmltei", nil, nil, contract.Runtime, contract.ExitRuntime},
		{"missing-body-html", "echo '<html/>'", "html", nil, nil, contract.Runtime, contract.ExitRuntime},
		{"short-csv", "echo 'one'", "csv", nil, nil, contract.Runtime, contract.ExitRuntime},
		{"extra-csv", "echo '" + csvRow("a") + "\n" + csvRow("b") + "'", "csv", nil, nil, contract.Runtime, contract.ExitRuntime},
		{"quoted-csv", `echo '"open'`, "csv", nil, nil, contract.Runtime, contract.ExitRuntime},
		{"partial-xml", "echo '<doc><main>text'", "xml", nil, nil, contract.Runtime, contract.ExitRuntime},
		{"partial-tei", "echo '<TEI><text>'", "xmltei", nil, nil, contract.Runtime, contract.ExitRuntime},
		{"partial-html", "echo '<html><body>text'", "html", nil, nil, contract.Runtime, contract.ExitRuntime},
		{"junk-xml", "echo '<doc><main>text</main></doc>junk'", "xml", nil, nil, contract.Runtime, contract.ExitRuntime},
		{"junk-tei", `echo '<TEI><text><body><div type="entry">text</div></body></text></TEI>junk'`, "xmltei", nil, nil, contract.Runtime, contract.ExitRuntime},
		{"junk-html", "echo '<html><body>text</body></html>junk'", "html", nil, nil, contract.Runtime, contract.ExitRuntime},
		{"wrong-root-xml", "echo '<other><main>text</main></other>'", "xml", nil, nil, contract.Runtime, contract.ExitRuntime},
		{"null-json", "echo 'null'", "json", nil, nil, contract.Runtime, contract.ExitRuntime},
		{"missing-text-json", `echo '{"comments":"hi"}'`, "json", nil, nil, contract.Runtime, contract.ExitRuntime},
		{"malformed-json", "echo '{'", "json", nil, nil, contract.Runtime, contract.ExitRuntime},
		{"trailing-json", `echo '{"text":"ok"} junk'`, "json", nil, nil, contract.Runtime, contract.ExitRuntime},
		{"encoding-text", `printf '\377'`, "text", nil, nil, contract.Runtime, contract.ExitRuntime},
		{"encoding-markdown", `printf '\377'`, "markdown", nil, nil, contract.Runtime, contract.ExitRuntime},
		{"limit", "printf '%8388609s' x", "text", nil, nil, contract.Runtime, contract.ExitRuntime},
		{"nonzero-exit", "exit 4", "", nil, nil, contract.Runtime, contract.ExitRuntime},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			t.Setenv("PATH", t.TempDir())
			if tc.body != "" {
				fake(t, tc.body)
			}
			args := tc.args
			if args == nil {
				args = []string{"-"}
			} else if len(args) == 1 && args[0] == "absent" {
				args = []string{filepath.Join(dir, "absent")}
			}
			flags := map[string]string{"format": tc.format}
			maps.Copy(flags, tc.flags)
			out := assertRefusal(t, provider.Call{Path: "trafilatura extract", Args: args, Flags: flags}, contract.Verdict{Lead: tc.code, Exit: tc.exit}, dir)
			if tc.name == "invalid-format" && (!strings.Contains(out.Errors[0].Message, "--format") || !strings.Contains(out.Errors[0].Hint, "xmltei")) {
				t.Fatalf("unexpected format message/hint: %+v", out.Errors[0])
			}
		})
	}
}

func TestInputValidatedBeforeProbe(t *testing.T) {
	dir := t.TempDir()
	subdir := filepath.Join(dir, "folder")
	if err := os.Mkdir(subdir, 0o700); err != nil {
		t.Fatal(err)
	}
	fifo := filepath.Join(dir, "pipe")
	if err := syscall.Mkfifo(fifo, 0o600); err != nil {
		t.Fatal(err)
	}
	valid := filepath.Join(dir, "page.html")
	if err := os.WriteFile(valid, []byte("<p>sample</p>\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		arg  string
		want contract.Verdict
	}{
		{"nonexistent", filepath.Join(dir, "missing.html"), contract.Verdict{Lead: client.CodeInput, Exit: contract.ExitUsage}},
		{"directory", subdir, contract.Verdict{Lead: client.CodeInput, Exit: contract.ExitUsage}},
		{"fifo", fifo, contract.Verdict{Lead: client.CodeInput, Exit: contract.ExitUsage}},
		{"regular-file", valid, contract.Verdict{Lead: contract.PrereqMissing, Exit: contract.ExitHuman}},
		{"stdin", "-", contract.Verdict{Lead: contract.PrereqMissing, Exit: contract.ExitHuman}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("PATH", "")
			assertRefusal(t, provider.Call{
				Path:  "trafilatura extract",
				Args:  []string{tc.arg},
				Flags: map[string]string{"format": "json"},
			}, tc.want, dir)
		})
	}
}
