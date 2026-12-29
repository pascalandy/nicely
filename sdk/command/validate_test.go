package command

import (
	"strings"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/spf13/cobra"
)

func TestBoundedInputs(t *testing.T) {
	catalogs, err := i18n.Load(i18n.Locales())
	if err != nil {
		t.Fatal(err)
	}
	p := catalogs.Printer("en")
	d := contract.Command{
		Args: []contract.Arg{{Name: "count", Type: contract.TypeInteger, Minimum: int64(0), Maximum: int64(2), Variadic: true}},
		Flags: []contract.Flag{
			{Name: "min", Value: "n", Type: contract.TypeNumber, Minimum: 0.5, Variadic: true},
			{Name: "max", Value: "n", Type: contract.TypeNumber, Maximum: 0.0},
			{Name: "color", Value: "name", Values: []string{"red", "blue"}},
		},
	}
	for _, tc := range []struct{ line, want string }{
		{"0 2 --min 0.5 --max 0", ""},
		{"0 3", "between 0 and 2"},
		{"-- -1", "between 0 and 2"},
		{"1.5", "Expected type integer"},
		{"--min 1 --min 0.4", "at least 0.5"},
		{"--min NaN", "Expected type number"},
		{"--max 0.01", "at most 0"},
		{"--color green", "red, blue"},
	} {
		c := &cobra.Command{Use: "run"}
		for _, f := range d.Flags {
			f.Summary = "flag.json"
			addFlag(c.Flags(), p, f)
		}
		if err := c.ParseFlags(strings.Fields(tc.line)); err != nil {
			t.Fatal(err)
		}
		got := invalid(p, c, d, c.Flags().Args())
		if tc.want == "" {
			if got != nil {
				t.Fatal(got)
			}
			continue
		}
		if got == nil || got.Code != contract.UsageInvalid || !strings.Contains(got.Message, tc.want) {
			t.Errorf("%s: %+v", tc.line, got)
		}
	}
}
