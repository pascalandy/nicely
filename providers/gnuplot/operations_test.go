package gnuplot

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

func invoke(t *testing.T, c provider.Call, code contract.Code, exit contract.ExitCode) map[string]any {
	t.Helper()
	c.JSON = true
	c.Mode = contract.NonInteractive
	c.Printer = testPrinter(t)
	out := Provider.Handlers[c.Path](t.Context(), c)
	got := registry(t).Finish(out, func(k contract.Code) contract.Problem { return contract.Problem{Code: k} }).Verdict
	if got.Lead != code || got.Exit != exit {
		t.Fatalf("%s %v: got %+v %+v, want %s %d", c.Path, c.Args, got, out, code, exit)
	}
	data, _ := out.Data.(map[string]any)
	return data
}

func TestPublication(t *testing.T) {
	for _, args := range [][]string{{"save", "input", "out"}, {"render", "dumb", "script", "input", "out"}} {
		t.Run(args[0], func(t *testing.T) {
			t.Chdir(t.TempDir())
			put := func(path, body string) {
				t.Helper()
				if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			put("input", "plot x")
			check := func(path, want string) {
				t.Helper()
				b, e := os.ReadFile(path)
				if want == "" && os.IsNotExist(e) {
					return
				}
				if e != nil || string(b) != want || want == "" {
					t.Fatalf("%s: %q %v", path, b, e)
				}
			}
			c := provider.Call{Path: "gnuplot " + args[0], Args: args[1:], Flags: map[string]string{"dry-run": "true"}}
			fake(t, "echo unexpected > out; exit 1")
			for _, exists := range []bool{false, true} {
				want := ""
				if exists {
					want = "original"
					put("out", want)
				}
				d := invoke(t, c, "", 0)
				if d["dry_run"] != true || d["overwrite"] != exists || d["pending_checks"] == nil {
					t.Fatal(d)
				}
				check("out", want)
			}
			delete(c.Flags, "dry-run")
			invoke(t, c, "CONFIRMATION_REQUIRED", 2)
			check("out", "original")
			c.Flags["force"] = "true"
			fake(t, "printf truncated")
			invoke(t, c, "RUNTIME", 1)
			check("out", "original")
			for _, tc := range []struct {
				path, force string
				code        contract.Code
				exit        contract.ExitCode
			}{
				{"out", "true", "GNUPLOT_OUTPUT_CONFLICT", 1},
				{"new", "true", "GNUPLOT_OUTPUT_CONFLICT", 1},
				{"appears", "false", "CONFIRMATION_REQUIRED", 2},
			} {
				c.Args[len(c.Args)-1] = tc.path
				c.Flags["force"] = tc.force
				fake(t, `set -e
 dir=${2%/*}
 echo '79 25 -1 1' > "$dir/bounds"
 printf '\nplot x notitle\n' > "$dir/session.gp"
 printf edited > `+tc.path+`
 printf '\f+---%120s' x`)
				invoke(t, c, tc.code, tc.exit)
				check(tc.path, "edited")
				check("input", "plot x")
				if files, e := filepath.Glob(".ncly-*"); e != nil || len(files) != 0 {
					t.Fatal(files, e)
				}
			}
		})
	}
}

func TestAnalysisAndPlots(t *testing.T) {
	fixtures := []string{}
	for _, name := range []string{"givens", "sing", "div"} {
		b, e := os.ReadFile("client/testdata/fit-" + name + ".stderr")
		if e != nil {
			t.Fatal(e)
		}
		fixtures = append(fixtures, string(b))
	}
	t.Chdir(t.TempDir())
	for path, body := range map[string]string{"table": "1 2\n2 4\n3 6\n4 8\n", "surface": "splot\tx*y", "valid": "plot x"} {
		if e := os.WriteFile(path, []byte(body), 0o600); e != nil {
			t.Fatal(e)
		}
	}
	fake(t, "exit 1")
	for _, a := range [][]string{{"data", "function", "sin(x)"}, {"data", "script", "valid"}, {"data", "grid", "table"}, {"surface", "function", "x"}, {"stats", "valid"}, {"fit", "table", "xy", "a*x+b", "NaN", "1"}, {"fit", "table", "xy", "a+b", "1", "1"}, {"fit", "table", "xy", "a*x", "1", "1"}} {
		invoke(t, provider.Call{Path: "gnuplot " + a[0], Args: a[1:]}, "GNUPLOT_INVALID_INPUT", 2)
	}
	invoke(t, provider.Call{Path: "gnuplot load", Args: []string{"missing"}}, "GNUPLOT_UNREADABLE_SCRIPT", 2)
	fit := provider.Call{Path: "gnuplot fit", Args: []string{"table", "xy", "a*x+b", "1", "1"}}
	for _, diag := range fixtures {
		fake(t, "printf '%s' '"+diag+"' >&2; exit 1")
		invoke(t, fit, "GNUPLOT_INVALID_INPUT", 2)
	}
	fake(t, "echo unrelated >&2; exit 1")
	invoke(t, fit, "RUNTIME", 1)
	for _, bad := range []string{"2 2 0 0", "1 2 0 -1", "0 2 0 NaN", "1 2 0"} {
		fake(t, "echo "+bad)
		invoke(t, fit, "RUNTIME", 1)
	}
	fake(t, "echo 0 2 0 0.5")
	if d := invoke(t, fit, "", 0); d["converged"] != false || d["wssr"] != 0.5 {
		t.Fatal(d)
	}
	fake(t, "echo 4 5 2 8")
	if d := invoke(t, provider.Call{Path: "gnuplot stats", Args: []string{"table"}}, "", 0); d["mean"] != 5.0 {
		t.Fatal(d)
	}
	for _, a := range [][]string{{"data", "lines", "table"}, {"surface", "surface", "x*y"}, {"load", "surface"}} {
		fake(t, `set -e
 case "$2" in
 -e) path=${3#load ?}; path=${path%?}; read -r line < "$path"; test "$line" = "splot x*y notitle" ;;
 *) read -r line < "$2"; case "$line" in 'splot x*y notitle'|'$D << EOD') ;; *) exit 1;; esac ;;
 esac
 printf '%s' '`+strings.Repeat("*"+strings.Repeat(" ", 78)+"\n", 25)+"'")
		invoke(t, provider.Call{Path: "gnuplot " + a[0], Args: a[1:]}, "", 0)
	}
}

func TestTruncatedPNG(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.WriteFile("data", []byte("1 2\n3 4\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	fake(t, `echo '640 480 2 4' > "${2%/*}/bounds"
 printf truncated`)
	invoke(t, provider.Call{Path: "gnuplot render", Args: []string{"png", "lines", "data", "out"}}, "RUNTIME", 1)
	if _, err := os.Stat("out"); !os.IsNotExist(err) {
		t.Fatal(err)
	}
}
