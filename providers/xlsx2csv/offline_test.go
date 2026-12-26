package xlsx2csv

import (
	"bytes"
	"context"
	"encoding/json"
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

type (
	flags = map[string]string
	lists = map[string][]string
)

func tool(t *testing.T, extra string) {
	t.Helper()
	bin := t.TempDir()
	writeFile(t, bin+"/xlsx2csv", "#!/bin/sh\nif [ \"$1\" = --version ]; then echo 0.8.8; exit; fi\n"+extra+"\necho 'One,,01-01-24,12:00,1.25'\n")
	if err := os.Chmod(bin+"/xlsx2csv", 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
}

func book(t *testing.T) string {
	return fixture(t, "book.xlsx")
}

func fixture(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile("live.json")
	if err != nil {
		t.Fatal(err)
	}
	var plan struct{ Fixtures map[string][]byte }
	if err := json.Unmarshal(b, &plan); err != nil {
		t.Fatal(err)
	}
	return string(plan.Fixtures[name])
}

func writeFile(t *testing.T, path, data string) string {
	t.Helper()
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func registry(t *testing.T) contract.Registry {
	t.Helper()
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	return m.Registry()
}

func newCall(t *testing.T, f flags, l lists, input, output string) provider.Call {
	t.Helper()
	sub, err := fs.Sub(locales, "locales")
	if err != nil {
		t.Fatal(err)
	}
	bundle, err := i18n.Load(i18n.Locales(), sub)
	if err != nil {
		t.Fatal(err)
	}
	if f == nil {
		f = flags{}
	}
	return provider.Call{Path: "xlsx2csv convert", Args: []string{input, output}, Flags: f, Lists: l, JSON: true, Printer: bundle.Printer("en")}
}

func run(t *testing.T, c provider.Call) (contract.Verdict, fields) {
	t.Helper()
	out := convert(t.Context(), c)
	data, _ := out.Data.(fields)
	return registry(t).Decide(out), data
}

func names(t *testing.T, dir string) string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var list []string
	for _, e := range entries {
		list = append(list, e.Name())
	}
	return strings.Join(list, " ")
}

func TestRefusals(t *testing.T) {
	raw := book(t)
	corrupt := []byte(raw)
	corrupt[90] ^= 1
	for n, tc := range map[string]struct {
		input, script string
		f             flags
		code          contract.Code
	}{
		"cut":       {raw[:len(raw)-12], "", nil, "XLSX2CSV_INPUT_INVALID"},
		"damaged":   {string(corrupt), "", nil, "XLSX2CSV_INPUT_INVALID"},
		"password":  {"\xd0\xcf\x11\xe0", "", nil, "XLSX2CSV_INPUT_INVALID"},
		"sheet":     {raw, "", flags{"name": "Nope"}, "XLSX2CSV_SHEET_MISSING"},
		"filter":    {raw, "", flags{"all": "true", "include": "Z"}, "XLSX2CSV_SHEET_MISSING"},
		"pattern":   {raw, "", flags{"all": "true", "include": "["}, contract.UsageInvalid},
		"delimiter": {raw, "", flags{"delimiter": "ab"}, contract.UsageInvalid},
		"mixed":     {raw, "", flags{"sheet": "1", "all": "true"}, contract.UsageInvalid},
		"date":      {raw, "", flags{"date": "%Q"}, contract.UsageInvalid},
		"unknown":   {raw, "echo 'Error: unknown' >&2; exit 1", nil, contract.Runtime},
		"partial":   {raw, "printf One; exit 0", nil, contract.Runtime},
		"malformed": {raw, "echo '\"bad'; exit 0", nil, contract.Runtime},
		"quote":     {raw, "echo '_csv.Error: need to escape, but no escapechar set' >&2; exit 1", flags{"quoting": "none"}, "XLSX2CSV_INPUT_INVALID"},
		"occupied":  {raw, "", nil, contract.ConfirmationRequired},
		"missing":   {raw, "", nil, contract.PrereqMissing},
		"parent":    {raw, "", nil, contract.UsageInvalid},
		"alias":     {raw, "", nil, contract.UsageInvalid},
	} {
		t.Run(n, func(t *testing.T) {
			tool(t, tc.script)
			dir := t.TempDir()
			in := writeFile(t, dir+"/in.xlsx", tc.input)
			out := dir + "/out.csv"
			want := contract.Verdict{Lead: tc.code, Exit: contract.ExitUsage}
			if tc.code == contract.Runtime {
				want.Exit = contract.ExitRuntime
			}
			switch n {
			case "missing":
				t.Setenv("PATH", "")
				want.Exit = contract.ExitHuman
			case "occupied":
				writeFile(t, out, "old")
			case "alias":
				out = in
			case "parent":
				out = dir + "/missing/../out"
			}
			providertest.Refuses(t, Provider, newCall(t, tc.f, nil, in, out), want, dir)
		})
	}
}

func TestConflict(t *testing.T) {
	for _, dry := range []string{"true", "false"} {
		d := t.TempDir()
		in := writeFile(t, d+"/book", book(t))
		out := writeFile(t, d+"/out", "old")
		tool(t, "echo competing >> '"+out+"'")
		v, _ := run(t, newCall(t, flags{"force": "true", "dry-run": dry}, nil, in, out))
		b, _ := os.ReadFile(out)
		if v.Lead != "XLSX2CSV_OUTPUT_CONFLICT" || v.Exit != 1 || string(b) != "oldcompeting\n" {
			t.Fatal(v, string(b))
		}
	}
}

func TestConvert(t *testing.T) {
	tool(t, "")
	old := syscall.Umask(0o077)
	defer syscall.Umask(old)
	d := t.TempDir()
	raw := book(t)
	t.Chdir(d)
	if err := os.MkdirAll("other/child", 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("other/child", "link"); err != nil {
		t.Fatal(err)
	}
	in := writeFile(t, "-é [a].xlsx", raw)
	for _, dry := range []string{"true", "false"} {
		c := newCall(t, flags{"dry-run": dry}, nil, in, "link/../out.csv")
		var b bytes.Buffer
		c.JSON = false
		c.Stdout = &b
		v, data := run(t, c)
		if v.Exit != 0 || data["bytes"] != 25 || data["rounded_numbers"] != 0 || !strings.Contains(b.String(), "25 bytes") {
			t.Fatal(v, data, b.String())
		}
		if dry == "true" && names(t, "other") != "child" {
			t.Fatal("dry run wrote output")
		}
	}
	b, err := os.ReadFile("other/out.csv")
	if err != nil || string(b) != "One,,01-01-24,12:00,1.25\n" {
		t.Fatal(err, string(b))
	}
	if info, err := os.Stat("other/out.csv"); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatal(info, err)
	}
}

func TestCancel(t *testing.T) {
	for _, tc := range []struct {
		signal os.Signal
		want   contract.Verdict
	}{
		{syscall.SIGINT, contract.Verdict{Lead: contract.Interrupted, Exit: contract.ExitInterrupted}},
		{syscall.SIGTERM, contract.Verdict{Lead: contract.Terminated, Exit: contract.ExitTerminated}},
	} {
		dir, marker := t.TempDir(), filepath.Join(t.TempDir(), "started")
		output := writeFile(t, filepath.Join(dir, "out.csv"), "old")
		tool(t, `: > '`+marker+`'; exec /bin/sleep 60`)
		call := newCall(t, flags{"force": "true"}, nil, writeFile(t, filepath.Join(dir, "in.xlsx"), book(t)), output)
		providertest.Cancels(t, registry(t), providertest.CancelCase{Marker: marker, Signal: tc.signal, Want: tc.want, Paths: []string{dir}}, func(ctx context.Context) contract.Outcome {
			return convert(ctx, call)
		})
	}
}
