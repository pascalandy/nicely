package client

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func TestInterveningChanges(t *testing.T) {
	for _, kind := range []string{"new target", "edited alias", "replaced source", "cancel", "symlink"} {
		t.Run(kind, func(t *testing.T) {
			t.Chdir(t.TempDir())
			alias := filepath.Join(t.TempDir(), "outside")
			plan := []Change{{From: "-a", To: "-next"}, {From: "b", To: "c"}}
			for i := range plan {
				must(t, os.WriteFile(plan[i].From, []byte("data"), 0o600))
				must(t, plan[i].prepare(t.Context()))
			}
			must(t, os.Link("b", alias))
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			switch kind {
			case "new target":
				must(t, os.WriteFile("c", []byte("keep"), 0o600))
			case "edited alias":
				must(t, os.WriteFile(alias, []byte("edit"), 0o600))
			case "replaced source":
				must(t, os.Rename("b", "original"))
				must(t, os.WriteFile("b", []byte("data"), 0o600))
			case "cancel":
				cancel()
			case "symlink":
				must(t, os.Rename("b", "original"))
				must(t, os.Symlink(alias, "b"))
			}
			if apply(ctx, plan) == nil {
				t.Fatal("accepted stale plan")
			}
			if !plan[0].matches(t.Context(), "-a") {
				t.Fatal("first file changed")
			}
			info, err := os.Stat(alias)
			must(t, err)
			if !os.SameFile(info, plan[1].info) {
				t.Fatal("lost outside inode")
			}
			data, err := os.ReadFile(alias)
			must(t, err)
			want := "data"
			if kind == "edited alias" {
				want = "edit"
			}
			if string(data) != want {
				t.Fatal("outside content changed")
			}
			if kind == "new target" {
				data, err = os.ReadFile("c")
				must(t, err)
				if string(data) != "keep" {
					t.Fatal("overwrote competing writer")
				}
			}
		})
	}
}

func TestUndoIdentity(t *testing.T) {
	t.Chdir(t.TempDir())
	c := Change{From: "old", To: "new"}
	must(t, os.WriteFile("old", []byte("data"), 0o600))
	must(t, c.prepare(t.Context()))
	must(t, apply(t.Context(), []Change{c}))
	data, err := json.Marshal([]Change{c})
	must(t, err)
	must(t, os.WriteFile("receipt", data, 0o600))
	_, err = readMap(t.Context(), "receipt", true)
	must(t, err)
	must(t, os.Rename("new", "aside"))
	must(t, os.WriteFile("new", []byte("data"), 0o600))
	if _, err = readMap(t.Context(), "receipt", true); !errors.Is(err, errInvalid) {
		t.Fatal("accepted different inode")
	}
}

func TestCaseAndLinks(t *testing.T) {
	t.Chdir(t.TempDir())
	must(t, os.WriteFile("-a", []byte("data"), 0o600))
	must(t, os.Symlink("-a", "link"))
	c := Change{From: "link", To: "out"}
	if !errors.Is(c.prepare(t.Context()), errInvalid) {
		t.Fatal("accepted symlink")
	}
	c.From, c.To = "-a", "-A"
	before, err := os.Stat("-a")
	must(t, err)
	other, lookup := os.Lstat("-A")
	err = c.prepare(t.Context())
	if lookup == nil {
		if !os.SameFile(before, other) || !errors.Is(err, errOccupied) {
			t.Fatalf("expected occupied case alias, got %v", err)
		}
		after, err := os.Stat("-a")
		must(t, err)
		if !os.SameFile(before, after) {
			t.Fatal("refusal changed source")
		}
	} else {
		if !os.IsNotExist(lookup) {
			t.Fatal(lookup)
		}
		must(t, err)
		must(t, apply(t.Context(), []Change{c}))
		if !c.matches(t.Context(), "-A") {
			t.Fatal("case rename lost identity")
		}
	}
}

func TestCleanInterveningChild(t *testing.T) {
	t.Chdir(t.TempDir())
	must(t, os.Mkdir("empty", 0o700))
	c := Change{From: "empty", To: "moved", emptyOnly: true}
	must(t, c.prepare(t.Context()))
	alias := filepath.Join(t.TempDir(), "alias")
	must(t, os.WriteFile(alias, []byte("keep"), 0o600))
	must(t, os.Link(alias, "empty/new"))
	if !errors.Is(apply(t.Context(), []Change{c}), errDrift) {
		t.Fatal("moved newly populated directory")
	}
	a, err := os.Stat(alias)
	must(t, err)
	b, err := os.Stat("empty/new")
	must(t, err)
	if !os.SameFile(a, b) {
		t.Fatal("split alias")
	}
}
