package mupdftools

import (
	"errors"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/providers/mupdftools/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

func TestMarginContract(t *testing.T) {
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		cmd            string
		low            float64
		valid, invalid []string
	}{
		{"split-poster", 0, []string{"0", "12.5", "14400"}, []string{"-0.5", "14400.5", "wide"}},
		{"trim", -14400, []string{"-14400", "-12.5", "0", "14400"}, []string{"-14400.5", "14400.5", "NaN"}},
	} {
		t.Run(tc.cmd, func(t *testing.T) {
			var margin contract.Flag
			for _, cmd := range m.Commands {
				if strings.Join(cmd.Path, " ") == "mupdftools "+tc.cmd {
					for _, flag := range cmd.Flags {
						if flag.Name == "margin" {
							margin = flag
						}
					}
				}
			}
			if margin.FlagType() != contract.TypeString || margin.Default != "0" {
				t.Errorf("margin type = %q, default = %#v, want string and %q", margin.FlagType(), margin.Default, "0")
			}
			for _, flags := range []map[string]string{nil, {"margin": ""}} {
				in := input{Call: provider.Call{Flags: flags}}
				if got := in.margin(tc.low); got != "0" || in.err != nil {
					t.Errorf("flags %#v: got %q, %v, want zero", flags, got, in.err)
				}
			}
			if err := executeManifestCLI(t, tc.cmd, "in.pdf", "out.pdf", "--margin="); err != nil {
				t.Errorf("empty margin: %v", err)
			}
			for _, raw := range tc.valid {
				in := input{Call: provider.Call{Flags: map[string]string{"margin": raw}}}
				if got := in.margin(tc.low); in.err != nil || got != raw {
					t.Errorf("margin %q: got %q, %v", raw, got, in.err)
				}
			}
			for _, raw := range tc.invalid {
				in := input{Call: provider.Call{Flags: map[string]string{"margin": raw}}}
				in.margin(tc.low)
				var usage *client.UsageError
				if !errors.As(in.err, &usage) || usage.Hint != "margin" {
					t.Errorf("margin %q: got %v, want margin usage error", raw, in.err)
				}
			}
		})
	}
}
