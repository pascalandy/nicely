package state

import (
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
)

func TestJobMovesMatchModel(t *testing.T) {
	data, err := os.ReadFile("../../../../verification/distill/Distill.tla")
	if err != nil {
		t.Fatal(err)
	}
	_, body, ok := strings.Cut(string(data), "\nMoves == {\n")
	rows, _, end := strings.Cut(body, "\n}\n")
	if !ok || !end {
		t.Fatal("Distill.tla must define Moves")
	}
	var code []string
	for _, m := range moves {
		code = append(code, fmt.Sprintf(`    [from |-> %q, on |-> %q, to |-> %q]`, m.from, m.on, m.to))
	}
	model := strings.Split(rows, ",\n")
	slices.Sort(code)
	slices.Sort(model)
	if !slices.Equal(code, model) {
		t.Fatalf("job moves differ:\nGo: %v\nTLA+: %v", code, model)
	}
}

func TestMove(t *testing.T) {
	seen := map[[2]string]bool{}
	for _, m := range moves {
		key := [2]string{m.from, m.on}
		if seen[key] {
			t.Fatalf("duplicate move %v", key)
		}
		seen[key] = true
		for _, start := range []string{m.from, m.to} {
			if got, err := Move(start, m.on); err != nil || got != m.to {
				t.Errorf("%s + %s = %s, %v; want %s", start, m.on, got, err, m.to)
			}
		}
	}
	if len(seen) != 12 {
		t.Fatalf("the contract requires 12 job moves, got %d", len(seen))
	}
	for _, pair := range [][2]string{{"missing", "verify"}, {"blocked", "verify"}, {"tested", "exclude"}, {"other", "verify"}, {"implemented", "other"}} {
		if got, err := Move(pair[0], pair[1]); err == nil || got != pair[0] {
			t.Errorf("illegal move %v produced %s, %v", pair, got, err)
		}
	}
}

func TestAttempt(t *testing.T) {
	a := Attempt{}
	check := func(want string) {
		t.Helper()
		if got := a.Phase(); got != want {
			t.Fatalf("got %s, want %s: %+v", got, want, a)
		}
	}
	check("intake")
	a.ID, a.Revision, a.Intake = "a", "original", true
	check("inventory")
	a.Inventory, a.Selected = true, []string{"check", "tuning-password-file"}
	check("scoped")
	a.Started = true
	check("implementing")
	a.Implemented = true
	check("verifying")
	a.Verified, a.Evidence = true, map[string]string{"check": "a", "extra": "a"}
	check("verifying")
	a.Evidence["tuning-password-file"] = "b"
	check("verifying")
	a.Evidence["tuning-password-file"] = "a"
	check("ready")
	delete(a.Evidence, "tuning-password-file")
	check("verifying")
	a.Evidence["tuning-password-file"] = "a"
	a.Blocked = true
	check("blocked")
	a.Blocked, a.Stopped = false, true
	check("stopped")
	a.Stopped, a.Selected = false, nil
	check("inventory")
}
