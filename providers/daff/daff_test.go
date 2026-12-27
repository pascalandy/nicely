package daff

import (
	"context"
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

func TestCheck(t *testing.T) {
	if e := provider.Check(Provider); e != nil {
		t.Fatal(e)
	}
}

func registry(t *testing.T) contract.Registry {
	m, e := contract.ParseManifest(manifest, "")
	if e != nil {
		t.Fatal(e)
	}
	return m.Registry()
}

func tool(t *testing.T, body string) {
	bin := t.TempDir()
	script := "#!/bin/sh\nif [ \"$1\" = version ]; then echo 1.4.2; exit; fi\n" + body + "\n"
	if e := os.WriteFile(bin+"/daff", []byte(script), 0o700); e != nil {
		t.Fatal(e)
	}
	t.Setenv("PATH", bin)
}

func fixture(t *testing.T, text string) provider.Call {
	sub, e := fs.Sub(locales, "locales")
	if e != nil {
		t.Fatal(e)
	}
	b, e := i18n.Load(i18n.Locales(), sub)
	if e != nil {
		t.Fatal(e)
	}
	dir := t.TempDir()
	in := dir + "/-été [1].csv"
	if e = os.WriteFile(in, []byte(text), 0o600); e != nil {
		t.Fatal(e)
	}
	return provider.Call{Path: "daff copy", Args: []string{in, dir + "/out.tsv"}, Flags: map[string]string{}, JSON: true, Printer: b.Printer("en")}
}

const (
	sample = "id,v\n1,a\n"
	write  = `printf 'id\tv\n1\ta\n' > "$3"`
)

func TestRefusals(t *testing.T) {
	for _, tc := range []struct {
		name, input, body string
		code              contract.Code
		exit              int
	}{
		{"cut", "id,v\n1,\"", "", "DAFF_INPUT_INVALID", 2},
		{"text", "not a table", "", "DAFF_INPUT_INVALID", 2},
		{"large", strings.Repeat("x", 4<<20+1), "", "DAFF_LIMIT", 2},
		{"output", sample, "", "DAFF_OUTPUT_INVALID", 2},
		{"patch", sample, "", "DAFF_PATCH_MISMATCH", 2},
		{"loss", sample, `printf 'id\tv\n1\tb\n' > "$3"`, "DAFF_LOSSY", 2},
		{"unknown", sample, "echo unexpected >&2; exit 9", "RUNTIME", 1},
		{"short", sample, `printf 'id\tv\n1' > "$3"`, "RUNTIME", 1},
		{"missing", sample, "", "PREREQ_MISSING", 78},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := fixture(t, tc.input)
			tool(t, tc.body)
			switch tc.name {
			case "missing":
				t.Setenv("PATH", t.TempDir())
			case "output":
				c.Args[1] = c.Args[0]
			case "patch":
				c.Path = "daff render"
				c.Args[1] += ".html"
			}
			providertest.Refuses(t, Provider, c, contract.Verdict{Lead: tc.code, Exit: contract.ExitCode(tc.exit)}, filepath.Dir(c.Args[0]))
		})
	}
}

func TestConflict(t *testing.T) {
	c := fixture(t, sample)
	out := c.Args[1]
	c.Flags["force"] = "true"
	if e := os.WriteFile(out, []byte("old"), 0o600); e != nil {
		t.Fatal(e)
	}
	tool(t, "echo other > '"+out+"'\n"+write)
	v := registry(t).Decide(handle(t.Context(), c))
	if v.Lead != "DAFF_OUTPUT_CONFLICT" || v.Exit != 1 {
		t.Fatal(v)
	}
	if b, _ := os.ReadFile(out); string(b) != "other\n" {
		t.Fatal(string(b))
	}
}

func TestCopy(t *testing.T) {
	c := fixture(t, sample)
	tool(t, write)
	for _, dry := range []string{"true", "false"} {
		c.Flags["dry-run"] = dry
		o := handle(t.Context(), c)
		if v := registry(t).Decide(o); v.Exit != 0 {
			t.Fatal(v, o)
		}
		b, e := os.ReadFile(c.Args[1])
		if dry == "true" && !os.IsNotExist(e) || dry == "false" && string(b) != "id\tv\n1\ta\n" {
			t.Fatal(e, string(b))
		}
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
		c := fixture(t, sample)
		marker := t.TempDir() + "/started"
		tool(t, `: > '`+marker+`'; exec /bin/sleep 60`)
		providertest.Cancels(t, registry(t), providertest.CancelCase{Marker: marker, Signal: tc.signal, Want: tc.want, Paths: []string{filepath.Dir(c.Args[0])}}, func(ctx context.Context) contract.Outcome { return handle(ctx, c) })
	}
}

func TestPermissionsAndText(t *testing.T) {
	c := fixture(t, sample)
	tool(t, write)
	dir := filepath.Dir(c.Args[0])
	if e := os.Chmod(dir, 0o500); e != nil {
		t.Fatal(e)
	}
	defer func() { _ = os.Chmod(dir, 0o700) }()
	providertest.Refuses(t, Provider, c, contract.Verdict{Lead: "DAFF_OUTPUT_INVALID", Exit: 2}, dir)
	if e := os.Chmod(dir, 0o700); e != nil {
		t.Fatal(e)
	}
	var text strings.Builder
	c.JSON = false
	c.Stdout = &text
	c.Flags["dry-run"] = "true"
	if v := registry(t).Decide(handle(t.Context(), c)); v.Exit != 0 || !strings.Contains(text.String(), "Would write") {
		t.Fatal(v, text.String())
	}
}

func TestParentPaths(t *testing.T) {
	c := fixture(t, sample)
	tool(t, write)
	dir := filepath.Dir(c.Args[0])
	if e := os.MkdirAll(dir+"/real/sub", 0o700); e != nil {
		t.Fatal(e)
	}
	if e := os.Symlink(dir+"/real/sub", dir+"/link"); e != nil {
		t.Fatal(e)
	}
	c.Args[1] = dir + "/missing/../out.tsv"
	providertest.Refuses(t, Provider, c, contract.Verdict{Lead: "DAFF_OUTPUT_INVALID", Exit: 2}, dir)
	c.Args[1] = dir + "/link/../out.tsv"
	for _, dry := range []string{"true", "false"} {
		c.Flags["dry-run"] = dry
		if v := registry(t).Decide(handle(t.Context(), c)); v.Exit != 0 {
			t.Fatal(v)
		}
	}
	if _, e := os.Stat(dir + "/real/out.tsv"); e != nil {
		t.Fatal(e)
	}
}

func TestMovedEditRoundTrip(t *testing.T) {
	c := fixture(t, "id,v\n1,a\n2,b\n3,c\n")
	c.Path = "daff diff"
	target := filepath.Dir(c.Args[0]) + "/target.csv"
	if err := os.WriteFile(target, []byte("id,v\n3,z\n1,a\n2,b\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	c.Args = []string{c.Args[0], target, c.Args[1]}
	// Daff restores the target, but the diff does not mark the move.
	tool(t, `case "$1" in
	diff) printf '@@,id,v\n->,3,c->z\n,1,a\n...,...,...\n' > "$3" ;;
	patch) printf 'id,v\n3,z\n1,a\n2,b\n' > "$3" ;;
	esac`)
	o := handle(t.Context(), c)
	if registry(t).Decide(o).Exit != 0 || o.Data.(fields)["round_trip"] != false {
		t.Fatal(o)
	}
}
