package ghostscript

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/sdk/provider"
)

// TestRunStartsWithoutInheritedOptionsAndWithSafeArguments checks what the fake gs receives: no inherited
// GS_OPTIONS or GS_DEVICE, the -dSAFER switch, the batch switches, and the input as the last argument.
func TestRunStartsWithoutInheritedOptionsAndWithSafeArguments(t *testing.T) {
	t.Setenv("GS_OPTIONS", "-dNOSAFER")
	t.Setenv("GS_DEVICE", "display")
	t.Setenv("GS_LIB", "/nonexistent/lib")
	t.Setenv("GS_FONTPATH", "/nonexistent/fonts")
	dir := t.TempDir()
	doc := pdfInput(t, dir)
	logs := t.TempDir()
	installFakeGS(t, `printf '%s\n' "$@" > "`+logs+`/args.txt"
/usr/bin/env > "`+logs+`/env.txt"
exit 0`)
	got := run(t, provider.Call{Path: "ghostscript validate-document", Args: []string{doc}, JSON: true, Printer: testPrinter(t)})
	if len(got.Errors) != 0 {
		t.Fatalf("unexpected errors: %+v", got.Errors)
	}
	env, err := os.ReadFile(filepath.Join(logs, "env.txt"))
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"GS_OPTIONS=", "GS_DEVICE=", "GS_LIB=", "GS_FONTPATH="} {
		if strings.Contains(string(env), "\n"+name) || strings.HasPrefix(string(env), name) {
			t.Fatalf("%s was inherited by gs", name)
		}
	}
	args, err := os.ReadFile(filepath.Join(logs, "args.txt"))
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(args)), "\n")
	for _, want := range []string{"-dSAFER", "-dBATCH", "-dNOPAUSE"} {
		if !slices.Contains(lines, want) {
			t.Fatalf("gs was not started with %s: %v", want, lines)
		}
	}
	if lines[len(lines)-1] != doc {
		t.Fatalf("the input is not the last argument: %v", lines)
	}
}
