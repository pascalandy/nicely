package client

import (
	"errors"
	"os"
	"testing"
)

func TestParse(t *testing.T) {
	for _, tc := range []struct {
		verb, reply string
		ok          bool
	}{
		{"clean", "one\ntwo\n", true},
		{"clean", "one\n", false},
		{"clean", "one\ntwo", false},
		{"list", "available sequences:\n\tdefault (*)\n", true},
		{"list", "sequences:\n", false},
		{"inspect", "", true},
		{"inspect", "\nfiles to ignore:\n\tfoo\n", true},
		{"inspect", "\n", false},
		{"inspect", "sequence name: default (*)\n\tsource file: rules\n\tcleaner: safe\n", true},
		{"inspect", "sequence name: default (*)\n\tsource file: rules\n", false},
	} {
		var r Result
		if parse(&r, "detox "+tc.verb, tc.reply, "ONE\ntwo\n") != tc.ok {
			t.Errorf("%q: %+v", tc.reply, r)
		}
	}
}

func TestMoveNeverReplaces(t *testing.T) {
	t.Chdir(t.TempDir())
	for _, name := range []string{"source", "competitor"} {
		if err := os.WriteFile(name, []byte(name), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := move("source", "competitor"); !errors.Is(err, os.ErrExist) {
		t.Fatalf("move: %v", err)
	}
	for _, name := range []string{"source", "competitor"} {
		if got, err := os.ReadFile(name); err != nil || string(got) != name {
			t.Fatalf("%s: %s %v", name, got, err)
		}
	}
}

func TestCleanWithoutFinalNewline(t *testing.T) {
	var r Result
	if !parse(&r, "detox clean", "First_name\nLast", "First name\nLast") || r.Count != 2 || r.Changed != 1 || r.Lines[1] != "Last" {
		t.Fatalf("%+v", r)
	}
}
