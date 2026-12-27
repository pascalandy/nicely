package yq

import (
	"os"
	"testing"
)

func TestHardLinkedDestinations(t *testing.T) {
	dir := t.TempDir()
	in := put(t, dir, "in.yaml", "a: 1\n")
	fakeYQ(t, `a: 1\0a: 1\0`, `case "$*" in *--split-exp*) echo 'a: 1' > "$TMPDIR/split/0=x.ncly"; echo 'a: 1' > "$TMPDIR/split/1=y.ncly";; esac`)
	first, second := dir+"/x.yaml", dir+"/y.yaml"
	if err := os.WriteFile(first, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(first, second); err != nil {
		t.Fatal(err)
	}
	_, v := decide(t, call(t, "split", []string{".", in, dir}, map[string]string{"force": "true"}))
	if v.Exit != 0 {
		t.Fatal(v)
	}
	for _, name := range []string{first, second} {
		if data, err := os.ReadFile(name); err != nil || len(data) == 0 || string(data) == "old" {
			t.Fatalf("did not replace %s: %v", name, err)
		}
	}
}
