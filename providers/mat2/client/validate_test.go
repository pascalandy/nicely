package client

import (
	"bytes"
	"encoding/json"
	"os"
	"testing"
)

func TestFormats(t *testing.T) {
	var plan struct{ Fixtures map[string][]byte }
	raw, err := os.ReadFile("../live.json")
	if err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal(raw, &plan); err != nil {
		t.Fatal(err)
	}
	for name, policy := range map[string]string{"a.css": "abort", "mixed.zip": "omit", "dot.png": "abort"} {
		data := plan.Fixtures[name]
		ext := extension(name)
		if !valid(ext, data, policy) {
			t.Fatal(name)
		}
		bad := data[:len(data)-1]
		if ext == ".css" {
			bad = []byte("/*unfinished")
		}
		if valid(ext, bad, policy) || matches(ext, data, bad, policy) {
			t.Fatal("accepted damage", name)
		}
	}
	z := plan.Fixtures["mixed.zip"]
	if valid(".zip", z, "abort") || len(members(z, "keep", true)) != 2 || len(members(z, "omit", true)) != 1 {
		t.Fatal("archive policy")
	}
	if !bytes.Equal(css(plan.Fixtures["a.css"]), []byte(" body { color: red; }")) {
		t.Fatal("comment removal")
	}
}
