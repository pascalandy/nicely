package khard

import (
	"os"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestNewAndCopyUID(t *testing.T) {
	dir := t.TempDir()
	c := testCall(t, dir)
	yamlInput := c.Args[0]
	srcCard := dir + "/source.vcf"
	if err := os.WriteFile(srcCard, []byte(sample), 0o600); err != nil {
		t.Fatal(err)
	}
	freshNew := "BEGIN:VCARD\nVERSION:3.0\nUID:fresh-new\nFN:Alice\nEND:VCARD\n"
	freshCopy := "BEGIN:VCARD\nVERSION:3.0\nUID:fresh-copy\nFN:Alice\nEND:VCARD\n"

	// Valid new and copy publish expected contact content and a fresh UID.
	for _, tc := range []struct {
		op     string
		input  string
		output string
		card   string
		uid    string
	}{
		{"new", yamlInput, dir + "/new.vcf", freshNew, "UID:fresh-new\n"},
		{"copy", srcCard, dir + "/copy.vcf", freshCopy, "UID:fresh-copy\n"},
	} {
		fake(t, `root=${2%/*}; printf '%s' '`+tc.card+`' > "$root/target/out.vcf"`)
		c.Path = "khard " + tc.op
		c.Args = []string{tc.input, tc.output}
		c.Flags = map[string]string{"dry-run": "true"}
		if o := handle(t.Context(), c); len(o.Errors) != 0 {
			t.Fatalf("%s dry-run failed: %+v", tc.op, o)
		}
		if _, err := os.Stat(tc.output); !os.IsNotExist(err) {
			t.Fatalf("%s dry-run created output: %v", tc.op, err)
		}
		c.Flags = nil
		if o := handle(t.Context(), c); len(o.Errors) != 0 {
			t.Fatalf("%s failed: %+v", tc.op, o)
		}
		got, err := os.ReadFile(tc.output)
		if err != nil || string(got) != tc.card {
			t.Fatalf("%s content: got %q (%v), want %q", tc.op, string(got), err, tc.card)
		}
		for _, want := range []string{"VERSION:3.0\n", "FN:Alice\n", tc.uid} {
			if !strings.Contains(string(got), want) {
				t.Fatalf("%s output missing %q: %q", tc.op, want, string(got))
			}
		}
		if tc.op == "copy" && strings.Contains(string(got), "UID:test\n") {
			t.Fatalf("copy reused source UID: %q", string(got))
		}
	}

	// Negative regressions: copy keeping source UID, copy/new omitting or emptying UID refuse with RUNTIME (exit 1).
	noUID := "BEGIN:VCARD\nVERSION:3.0\nFN:Alice\nEND:VCARD\n"
	emptyUID := "BEGIN:VCARD\nVERSION:3.0\nUID:\nFN:Alice\nEND:VCARD\n"
	wantRuntime := contract.Verdict{Lead: contract.Runtime, Exit: contract.ExitRuntime}
	for _, tc := range []struct {
		name  string
		op    string
		input string
		card  string
	}{
		{"copy-same-uid", "copy", srcCard, sample},
		{"copy-missing-uid", "copy", srcCard, noUID},
		{"copy-empty-uid", "copy", srcCard, emptyUID},
		{"new-missing-uid", "new", yamlInput, noUID},
		{"new-empty-uid", "new", yamlInput, emptyUID},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fake(t, `root=${2%/*}; printf '%s' '`+tc.card+`' > "$root/target/out.vcf"`)
			call := c
			call.Path = "khard " + tc.op
			call.Args = []string{tc.input, dir + "/" + tc.name + ".vcf"}
			call.Flags = nil
			providertest.Refuses(t, Provider, call, wantRuntime, dir)
		})
	}
}
