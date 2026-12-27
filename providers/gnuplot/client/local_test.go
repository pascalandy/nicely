package client

import (
	"os"
	"strings"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
)

func TestPublish(t *testing.T) {
	t.Chdir(t.TempDir())
	old := syscall.Umask(0o077)
	defer syscall.Umask(old)
	content := []byte("plot x\n")
	a := Artifact{Output: platform.FileOutput{Path: "out"}, produce: func() ([]byte, *contract.Outcome) { return content, nil }}
	if _, _, err := a.Publish(); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat("out")
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatal(info, err)
	}
	content = []byte("plot x*x\n")
	if _, _, err := a.Publish(); err == nil {
		t.Fatal("competing create")
	}
	got, err := os.ReadFile("out")
	if err != nil || string(got) != "plot x\n" {
		t.Fatal(string(got), err)
	}
	a.Output.Replace = true
	if _, _, err := a.Publish(); err != nil {
		t.Fatal(err)
	}
	got, err = os.ReadFile("out")
	if err != nil || string(got) != string(a.Content) {
		t.Fatal(string(got), err)
	}
}

func TestBounds(t *testing.T) {
	for _, s := range []string{"1e-308", "1e-999", "NaN", "1e101", "1;quit"} {
		if numeric(s) {
			t.Error(s)
		}
	}
	for _, term := range strings.Fields(terminals) {
		if verified(term, []byte("short")) {
			t.Error(term)
		}
	}
	for _, s := range []string{"f(x)=f(x)\nplot f(x)", "a=system(1)\nplot x", "plot x\nload 'a'", "plot ARG1", "splot x;quit"} {
		p := plotPlan{vars: " x pi "}
		if _, ok := p.script(s); ok {
			t.Error(s)
		}
	}
	t.Chdir(t.TempDir())
	for _, s := range []string{"1 2 3\n1 2 4", "0 0 1\n1 0 2\n0 1 3", "1 2 3\n2 3 quit"} {
		if err := os.WriteFile("data", []byte(s), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, ok := source("image", "data"); ok {
			t.Error(s)
		}
	}
}
