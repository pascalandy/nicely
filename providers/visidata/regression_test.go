package visidata

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func invoke(t *testing.T, job string, args ...string) contract.Outcome {
	t.Helper()
	return handle(t.Context(), provider.Call{Path: "visidata " + job, Args: args, Printer: testPrinter(t), JSON: true})
}

func TestLocalReads(t *testing.T) {
	t.Chdir(t.TempDir())
	fixture(t, "d.csv", "name,num\nz,1\na,2\n")
	for _, tc := range []struct {
		name, job, log, want string
		args                 []string
	}{
		{"cell", "cell", "", "2", []string{"d.csv", "1", "1"}},
		{"sort-asc", "replay", "sort-asc", "name\tnum\na\t2\nz\t1", []string{"d.csv", "log"}},
		{"sort-desc", "replay", "sort-desc", "name\tnum\nz\t1\na\t2", []string{"d.csv", "log"}},
		{"choose-column", "replay", "go-right\nsort-desc", "name\tnum\na\t2\nz\t1", []string{"d.csv", "log"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fixture(t, "log", tc.log)
			fake(t, "printf '%s\\n' '"+tc.want+"'")
			out := invoke(t, tc.job, tc.args...)
			if len(out.Errors) > 0 {
				t.Fatal(out)
			}
			data := out.Data.(fields)
			if data["value"] != tc.want {
				t.Fatal(data)
			}
			if tc.name == "choose-column" && (data["first_source_row"] != 1 || data["ascending"] != false) {
				t.Fatal(data)
			}
		})
	}
}

func TestOptionValues(t *testing.T) {
	const raw = `[{"option":"x","global_value":1,"default":false,"description":"help"},{"option":"y","global_value":"","description":"text"}]`
	fake(t, "printf '%s' '"+raw+"'")
	out := invoke(t, "options")
	if len(out.Errors) != 0 {
		t.Fatal(out)
	}
	b, err := json.Marshal(out.Data.(fields)["options"])
	if err != nil || string(b) != `[{"default":false,"description":"help","global_value":1,"option":"x"},{"default":null,"description":"text","global_value":"","option":"y"}]` {
		t.Fatal(string(b), err)
	}
}

func TestPreparation(t *testing.T) {
	t.Chdir(t.TempDir())
	fake(t, "exit 1")
	for _, tc := range []struct{ name, data, dest string }{
		{"oversize", "a\n" + strings.Repeat("x", 899999), "out.tsv"},
		{"tab", "a,b\n\"x\ty\",2\n", "out.tsv"},
		{"newline", "a,b\n\"x\ny\",2\n", "out.tsv"},
		{"bom", "\ufeffa,b\nx,2\n", "out.tsv"},
		{"pipe", "a,b\nx|y,2\n", "out.psv"},
		{"unknown", "a,b\nx,2\n", "out.unknown"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fixture(t, "d.csv", tc.data)
			call := provider.Call{Path: "visidata export", Args: []string{"d.csv", tc.dest}, Printer: testPrinter(t)}
			providertest.Refuses(t, Provider, call, contract.Verdict{Lead: contract.UsageInvalid, Exit: contract.ExitUsage}, "d.csv")
		})
	}
}

func TestHints(t *testing.T) {
	t.Chdir(t.TempDir())
	fixture(t, "d.csv", "a,b\nx,2\n")
	fixture(t, "bad.vdx", "exec-python\n")
	fake(t, "exit 1")
	for _, tc := range []struct {
		job, hint string
		args      []string
	}{
		{"sheet", "900000", []string{"missing"}},
		{"cell", "zero", []string{"d.csv", "2", "0"}},
		{"replay", "4096", []string{"d.csv", "bad.vdx"}},
		{"export", "directory", []string{"d.csv", "missing/out.tsv"}},
	} {
		out := invoke(t, tc.job, tc.args...)
		if len(out.Errors) != 1 || !strings.Contains(out.Errors[0].Hint, tc.hint) {
			t.Fatal(out)
		}
	}
}

func TestJSONDestination(t *testing.T) {
	t.Chdir(t.TempDir())
	fixture(t, "d.csv", "a,b\n x,2\n")
	const data = `[{"a":" x","b":"2"}]`
	for _, v := range []string{`[{"a":"x","b":"2"}]`, data + "junk", data} {
		fake(t, `case "$*" in *"-of jsonla"*) echo '["a","b"]'; echo '[" x","2"]'; exit 0;; esac
case "$*" in *--csv-skipinitialspace=False*) ;; *) exit 1;; esac
for last do :; done
printf '%s' '`+v+`' > "$last"`)
		out := invoke(t, "export", "d.csv", "dest.json")
		b, err := os.ReadFile("dest.json")
		if v == data {
			if err != nil || string(b) != data || len(out.Errors) != 0 {
				t.Fatal(string(b), err, out)
			}
		} else if !os.IsNotExist(err) || len(out.Errors) != 1 {
			t.Fatal(out, err)
		}
	}
}

func TestProfilePublication(t *testing.T) {
	t.Chdir(t.TempDir())
	fixture(t, "d.csv", "a,b\nx,2\n")
	fixture(t, "vd.pyprof", "preserve")
	key := ")\x03z\x01fi\x01\x00\x00\x00z\x01g"
	count := "i\x01\x00\x00\x00"
	duration := "g\x00\x00\x00\x00\x00\x00\x00\x00"
	valid := "{" + key + ")\x05" + count + count + duration + duration + "{00"
	for _, v := range []string{valid[:len(valid)-1], valid} {
		source := t.TempDir() + "/source"
		fixture(t, source, v)
		fake(t, "/bin/cp '"+source+"' vd.pyprof\nprintf 'a\\tb\\nx\\t2\\n'")
		out := invoke(t, "profile", "d.csv", "out.prof")
		b, err := os.ReadFile("out.prof")
		if v == valid {
			if len(out.Errors) != 0 || err != nil || string(b) != valid {
				t.Fatal(out, err)
			}
		} else if !os.IsNotExist(err) || len(out.Errors) != 1 {
			t.Fatal(out, err)
		}
		if b, err := os.ReadFile("vd.pyprof"); err != nil || string(b) != "preserve" {
			t.Fatal(err)
		}
	}
}
