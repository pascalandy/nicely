package trafilatura

import (
	"errors"
	"testing"

	"github.com/pascalandy/nicely/sdk/command"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/spf13/cobra"
)

func TestPrecisionRecallSwitches(t *testing.T) {
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	p := testPrinter(t)
	for _, tc := range []struct {
		flags    []string
		conflict bool
	}{
		{[]string{"--precision", "--recall=false"}, false},
		{[]string{"--precision=false", "--recall"}, false},
		{[]string{"--precision=false", "--recall=false"}, false},
		{[]string{"--precision", "--recall", "--recall=false"}, false},
		{[]string{"--precision", "--recall"}, true},
		{[]string{"--precision=false", "--recall", "--precision"}, true},
	} {
		root := &cobra.Command{Use: "ncly", SilenceErrors: true, SilenceUsage: true}
		command.AddGlobalFlags(root, p)
		command.AddManifest(root, p, p, m, func(contract.Command) func(*cobra.Command, []string) error {
			return func(*cobra.Command, []string) error { return nil }
		})
		root.SetArgs(append([]string{"trafilatura", "extract", "page.html"}, tc.flags...))
		err := root.Execute()
		if !tc.conflict {
			if err != nil {
				t.Errorf("%v: %v", tc.flags, err)
			}
			continue
		}
		var failure *command.Failure
		if !errors.As(err, &failure) || len(failure.Outcome.Errors) != 1 || failure.Outcome.Errors[0].Code != contract.UsageInvalid {
			t.Errorf("%v: got %v, want USAGE_INVALID", tc.flags, err)
		}
	}
}
