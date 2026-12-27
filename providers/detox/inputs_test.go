package detox

import (
	"os"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestInvalidNames(t *testing.T) {
	call, _, dir := setup(t, "exit 1")
	call.Path = "detox clean"
	want := contract.Verdict{Lead: contract.UsageInvalid, Exit: contract.ExitUsage}
	refuse := func() {
		t.Helper()
		out := handle(t.Context(), call)
		if len(out.Errors) != 1 || out.Errors[0].Code != contract.UsageInvalid {
			t.Fatalf("%s %v: %+v", call.Path, call.Args, out)
		}
	}
	for _, text := range []string{"", "x\n\ny", "\xff", "a\r", "a\x00", strings.Repeat("a", 256), strings.Repeat("a\n", 1<<19) + "a"} {
		if err := os.WriteFile("names", []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		call.Args = []string{"names"}
		refuse()
	}
	if err := os.Symlink("A B", "alias"); err != nil {
		t.Fatal(err)
	}
	for _, verb := range []string{"clean", "rename"} {
		call.Path = "detox " + verb
		for _, path := range []string{"missing", "."} {
			call.Args = []string{path}
			refuse()
		}
	}
	call.Args = []string{"alias"}
	providertest.Refuses(t, Provider, call, want, dir)
}

func TestInvalidRules(t *testing.T) {
	call, _, dir := setup(t, "echo 'detox: error parsing config file bad: syntax error' >&2; exit 1")
	if err := os.WriteFile("bad", []byte("not valid detoxrc {\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	call.Flags["rules"] = "bad"

	providertest.Refuses(t, Provider, call, contract.Verdict{Lead: contract.UsageInvalid, Exit: contract.ExitUsage}, dir)
}
