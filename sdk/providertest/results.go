package providertest

import (
	"fmt"
	"slices"
	"testing"

	"github.com/pascalandy/nicely/sdk/provider"
)

// RequiresAll keeps the request fixed while a successful fake omits required results.
// Setup gets a fresh list of exactly the results to return for that run.
func RequiresAll(t *testing.T, p provider.Provider, command string, items []string, setup func(*testing.T, []string) FileCase) {
	t.Helper()
	if len(items) < 2 {
		t.Fatal("supply at least two required results")
	}
	run := func(name string, results []string, success bool) {
		t.Run(command+"/"+name, func(t *testing.T) {
			if err := checkDamage(t, p, command, setup(t, results), success); err != nil {
				t.Fatal(err)
			}
		})
	}
	run("control", slices.Clone(items), true)
	for i := range items {
		run(fmt.Sprintf("without-%d", i+1), slices.Concat(items[:i], items[i+1:]), false)
	}
	run("empty", nil, false)
}
