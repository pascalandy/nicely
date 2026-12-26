package client

import (
	"os"
	"testing"

	"github.com/pascalandy/nicely/sdk/provider"
)

func TestChangedAfterPlan(t *testing.T) {
	for _, name := range []string{"a", "b"} {
		t.Chdir(t.TempDir())
		c := Client{Files: map[string]os.FileInfo{}}
		for _, p := range []string{"a", "b"} {
			if err := os.WriteFile(p, []byte("one"), 0o600); err != nil {
				t.Fatal(err)
			}
			info, err := os.Stat(p)
			if err != nil {
				t.Fatal(err)
			}
			c.Files[p] = info
		}
		plan, err := c.Plan(t.Context(), Matches{Groups: [][]string{{"a", "b"}}, Duplicates: 1}, "hardlink")
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(name, []byte("two"), 0o600); err != nil {
			t.Fatal(err)
		}
		stamp := c.Files[name].ModTime()
		if err = os.Chtimes(name, stamp, stamp); err != nil {
			t.Fatal(err)
		}
		if c.Apply(t.Context(), provider.Call{}, plan) == nil {
			t.Fatal("changed file accepted")
		}
		data, err := os.ReadFile(name)
		if err != nil || string(data) != "two" || !same("b", c.Files["b"]) {
			t.Fatal("changed file touched")
		}
	}
}
