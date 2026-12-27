package gnuplot

import (
	"context"
	"hash/crc32"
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

func registry(t *testing.T) contract.Registry {
	t.Helper()
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	return m.Registry()
}

func fake(t *testing.T, body string) {
	t.Helper()
	bin := t.TempDir()
	script := "#!/bin/sh\nif [ \"$1\" = --version ]; then echo 'gnuplot 6.0 patchlevel 6'; exit 0; fi\n" + body + "\n"
	if err := os.WriteFile(filepath.Join(bin, "gnuplot"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
}

func TestProvider(t *testing.T) {
	if err := provider.Check(Provider); err != nil {
		t.Fatal(err)
	}
	diagnostic, err := os.ReadFile("client/testdata/undefined.stderr")
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(t.TempDir())
	write := func(path, body string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("-square", "plot\tx**2")
	write("param", "plot ARG1")
	if err := os.MkdirAll("real/sub", 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("real/sub", "link"); err != nil {
		t.Fatal(err)
	}
	write("real/-square", "plot x**2")
	write("wrong", "set term dumb")
	write("real/wrong", "plot x**2")
	r := registry(t)
	printer := testPrinter(t)
	check := func(command string, code contract.Code, exit contract.ExitCode, args ...string) {
		t.Helper()
		for _, json := range []bool{true, false} {
			var buf strings.Builder
			out := draw(t.Context(), provider.Call{Path: "gnuplot " + command, Args: args, Printer: printer, JSON: json, Stdout: &buf})
			got := r.Finish(out, func(c contract.Code) contract.Problem { return contract.Problem{Code: c} }).Verdict
			if got.Exit != exit || got.Lead != code {
				t.Fatalf("%s %v: %+v %+v", command, args, got, out)
			}
			if exit == 0 {
				data, _ := out.Data.(map[string]any)
				chart, ok := data["chart"].(string)
				if !ok || data["chart_crc32"] != crc32.ChecksumIEEE([]byte(chart)) || data["marks"] != 8 || json && buf.Len() != 0 || !json && buf.String() != chart+"\n" {
					t.Fatalf("unexpected chart %v %q", out, buf.String())
				}
			}
		}
	}
	t.Setenv("PATH", t.TempDir())
	check("plot", "PREREQ_MISSING", 78, "x")
	check("call", "PREREQ_MISSING", 78, "param", "3")
	check("script", "PREREQ_MISSING", 78, "-square")
	fake(t, "exit 1")
	check("plot", "RUNTIME", 1, "x")
	check("plot", "GNUPLOT_INVALID_INPUT", 2, "x; quit")
	for _, path := range []string{"real", "missing/../-square", "missing"} {
		check("script", "GNUPLOT_UNREADABLE_SCRIPT", 2, path)
	}
	check("call", "GNUPLOT_UNREADABLE_SCRIPT", 2, "missing", "1")
	for _, body := range []string{"set term dumb", "load 'file'", "plot x\nquit", "plot x" + strings.Repeat(" ", 1020)} {
		write("bad", body)
		check("script", "GNUPLOT_INVALID_INPUT", 2, "bad")
	}
	for _, arg := range []string{"1e-308", "1;quit", "NaN", "1e999", "--1"} {
		check("call", "GNUPLOT_INVALID_INPUT", 2, "param", arg)
	}
	fake(t, "echo bad")
	check("plot", "RUNTIME", 1, "x")
	fake(t, "printf '%s' '"+string(diagnostic)+"' >&2; exit 1")
	for _, expr := range []string{"1/0", "log(-1)", "sqrt(-1)", "exp(1000)"} {
		check("plot", "GNUPLOT_INVALID_INPUT", 2, expr)
	}
	for _, key := range []string{"GNUHELP", "GNUPLOT_LIB", "PAGER", "SHELL", "FIT_LOG", "GDFONTPATH"} {
		t.Setenv(key, "unexpected")
	}
	row := strings.Repeat(" ", 79)
	rows := strings.Split(strings.Repeat(row+"\n", 24)+row, "\n")
	rows[1] = "+---" + row[4:]
	rows[12] = "********" + row[8:]
	rows[22] = "---+" + row[4:]
	fake(t, `set -e
 test -z "$GNUHELP$GNUPLOT_LIB$PAGER$FIT_LOG$GDFONTPATH"
 test "$SHELL" != unexpected
 test "$1" = -d
 case "$2" in
 -e) test "$3" = "plot sin(x) notitle" ;;
 -c) { read -r bind; read -r line; } < "$3"
 test "$bind" = "ARG1 = real(ARG1)"
 test "$line" = "plot ARG1 notitle"
 test "$4" = "-30.0" ;;
 *) read -r line < "$2"; test "$line" = "plot x**2 notitle" ;;
 esac
 printf '%s\n' '`+strings.Join(rows, "\n")+"'")
	check("plot", "", 0, "sin(x)")
	check("script", "", 0, "-square")
	check("script", "", 0, "link/../wrong")
	check("call", "", 0, "param", "-3e1")
}

func TestCancels(t *testing.T) {
	started := filepath.Join(t.TempDir(), "started")
	fake(t, ": > '"+started+"'; exec /bin/sleep 10")
	printer := testPrinter(t)
	providertest.Cancels(t, registry(t), providertest.CancelCase{Marker: started, Signal: syscall.SIGINT, Want: contract.Verdict{Lead: contract.Interrupted, Exit: contract.ExitInterrupted}}, func(ctx context.Context) contract.Outcome {
		return draw(ctx, provider.Call{Path: "gnuplot plot", Args: []string{"x"}, JSON: true, Printer: printer})
	})
}

func TestLocalRefusals(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.WriteFile("data", []byte("1 2\n3 4\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Link("data", "alias"); err != nil {
		t.Fatal(err)
	}
	printer := testPrinter(t)
	fake(t, "printf truncated")
	for _, test := range []struct {
		path string
		args []string
		code contract.Code
		exit contract.ExitCode
	}{
		{"render", []string{"png", "lines", "data", "alias"}, "GNUPLOT_INVALID_INPUT", 2},
		{"render", []string{"svg", "function", "x;quit", "out"}, "GNUPLOT_INVALID_INPUT", 2},
		{"save", []string{"missing", "out"}, "GNUPLOT_UNREADABLE_SCRIPT", 2},
		{"render", []string{"png", "script", "missing", "out"}, "GNUPLOT_UNREADABLE_SCRIPT", 2},
		{"render", []string{"png", "lines", "data", "missing/out"}, "GNUPLOT_INVALID_INPUT", 2},
		{"save", []string{"data", "out"}, "GNUPLOT_INVALID_INPUT", 2},
	} {
		providertest.Refuses(t, Provider, provider.Call{Path: "gnuplot " + test.path, Args: test.args, Printer: printer}, contract.Verdict{Lead: test.code, Exit: test.exit}, "data", "alias", "out")
	}
}
