package contract

import (
	"errors"
	"testing"
)

func TestEveryProgramHasACommand(t *testing.T) {
	const manifest = `format_version = 1
contract_version = 1
domain = "demo"
[programs.enc]
[programs.dec]
[[commands]]
path = "demo"
summary = "demo"
[[commands]]
path = "demo encode"
summary = "encode"
`
	if _, err := ParseManifest([]byte(manifest+"requires = { bins = ['enc','dec'] }"), "demo"); err != nil {
		t.Fatal(err)
	}
	_, err := ParseManifest([]byte(manifest+"requires = { bins = ['enc'] }"), "demo")
	if issue, ok := errors.AsType[*RuleError](err); !ok || issue.Rule != "extension.program" || issue.Data["Name"] != "dec" {
		t.Fatalf("unused decoder: %v", err)
	}
}
