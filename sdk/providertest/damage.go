package providertest

import (
	"bytes"
	"fmt"
	"maps"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

// FileCase supplies a fresh call and the files or folders a refusal must preserve.
// Set Refusal for input errors that both the dry run and execution must report.
// AllowEmpty, AllowCuts and AllowTrailing give format-specific reasons to require success for those variants.
type FileCase struct {
	Call                                 provider.Call
	Protected                            []string
	Refusal                              contract.Verdict
	AllowEmpty, AllowCuts, AllowTrailing string
}

// DamagedFile passes each variant to setup as an input or a successful fake's output.
func DamagedFile(t *testing.T, p provider.Provider, command string, whole []byte, setup func(*testing.T, []byte) FileCase) {
	t.Helper()
	if len(whole) < 4 {
		t.Fatal("supply a complete fixture of at least four bytes")
	}
	for _, tc := range []struct {
		name string
		data []byte
	}{
		{"control", whole}, {"empty", nil}, {"half", whole[:len(whole)/2]}, {"cut", whole[:len(whole)-1]}, {"trailing", append(bytes.Clone(whole), "junk"...)},
	} {
		t.Run(command+"/"+tc.name, func(t *testing.T) {
			c := setup(t, bytes.Clone(tc.data))
			success := tc.name == "control"
			switch tc.name {
			case "empty":
				success = strings.TrimSpace(c.AllowEmpty) != ""
			case "trailing":
				success = strings.TrimSpace(c.AllowTrailing) != ""
			case "cut", "half":
				success = strings.TrimSpace(c.AllowCuts) != ""
			}
			if err := checkDamage(t, p, command, c, success); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func checkDamage(t *testing.T, p provider.Provider, command string, c FileCase, success bool) error {
	return checkFile(t, p, command, c, success, contract.Verdict{})
}

func checkFile(t *testing.T, p provider.Provider, command string, c FileCase, success bool, want contract.Verdict) error {
	call := c.Call
	if call.Path != command || p.Handlers[command] == nil || len(c.Protected) == 0 {
		return fmt.Errorf("expected handler call for %q and protected paths", command)
	}
	if !success && want == (contract.Verdict{}) && c.Refusal != (contract.Verdict{}) {
		return checkRefusal(t.Context(), p, c.Call, c.Refusal, c.Protected)
	}
	m, err := contract.ParseManifest(p.Manifest, "")
	if err != nil {
		return err
	}
	before, err := snapshotFiles(c.Protected, false)
	if err != nil {
		return err
	}
	call = machineCall(m, call, false)
	out := p.Handlers[command](t.Context(), call)
	v, err := refusalVerdict(m.Registry(), out)
	if err != nil {
		return err
	}
	if want != (contract.Verdict{}) && v != want {
		return fmt.Errorf("diagnostic returned %+v, want %+v", v, want)
	}
	if (v.Exit == 0) != success {
		return fmt.Errorf("file acceptance: got %+v, want success=%t", v, success)
	}
	if !success {
		if out.Effect != contract.NoEffect {
			return fmt.Errorf("refusal reported an effect")
		}
		after, err := snapshotFiles(c.Protected, false)
		if err != nil {
			return err
		}
		if !maps.Equal(before, after) {
			return fmt.Errorf("refusal changed protected paths %v", c.Protected)
		}
	}
	return nil
}
