package client

import (
	"os"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
)

func TestPartialPublication(t *testing.T) {
	dir := t.TempDir()
	first := dir + "/first.ics"
	second := dir + "/second.ics"
	plans := []destination{
		{out: platform.FileOutput{Path: first}, data: []byte("first")},
		{out: platform.FileOutput{Path: second}, data: []byte("second")},
	}
	// Another writer wins the second name after preflight.
	if err := os.WriteFile(second, []byte("other"), 0o600); err != nil {
		t.Fatal(err)
	}
	r, o := publishAll(provider.Call{JSON: true}, plans)
	if r.Count != 1 || r.Outputs[0] != first || o == nil || o.Errors[0].Code != contract.ConfirmationRequired {
		t.Fatal(r, o)
	}
	for path, want := range map[string]string{first: "first", second: "other"} {
		if data, err := os.ReadFile(path); err != nil || string(data) != want {
			t.Fatal(path, string(data), err)
		}
	}
}
