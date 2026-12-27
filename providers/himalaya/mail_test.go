package himalaya

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestMailRefusals(t *testing.T) {
	dir := t.TempDir()
	fake(t, "2.2.1", "exit 1")
	c := callFor(t, dir)
	c.Mode = contract.NonInteractive
	out := handle(t.Context(), c)
	if v := contract.Core.Decide(out); v.Lead != contract.ConfirmationRequired || v.Exit != 2 {
		t.Fatal(v)
	}
	bad := contract.Verdict{Lead: contract.UsageInvalid, Exit: 2}
	for _, id := range []string{"-option", ".hidden", "a/b", "a\\b", "a\nb"} {
		c.Args[3] = id
		providertest.Refuses(t, Provider, c, bad, dir)
	}
	file := filepath.Join(dir, "letter")
	if err := os.WriteFile(file, []byte("Subject: incomplete"), 0o600); err != nil {
		t.Fatal(err)
	}
	c.Path = "himalaya message add"
	c.Args[3] = file
	providertest.Refuses(t, Provider, c, bad, dir)
	c.Path = "himalaya attachment download"
	c.Args = []string{"mbox", dir, "inbox", "abc", "3", file}
	providertest.Refuses(t, Provider, c, contract.Verdict{Lead: "HIMALAYA_OCCUPIED", Exit: 2}, dir)
}

func TestMaildirGeneratedID(t *testing.T) {
	dir := t.TempDir()
	fake(t, "2.2.1", `case "$4 $5" in
"message add") echo '{"id":"17.#0M123P9.local","sent":false}';;
"message read") echo '{"parts":[{"body":"sample"}]}';;
"message delete") echo '{"action":"moved-to-trash","count":1}';;
*) exit 1;;
esac`)
	file := filepath.Join(dir, "letter")
	if err := os.WriteFile(file, []byte("Subject: sample\r\n\r\nBody"), 0o600); err != nil {
		t.Fatal(err)
	}
	c := callFor(t, dir)
	c.Path = "himalaya message add"
	c.Args = []string{"maildir", dir, "inbox", file}
	c.Flags["force"] = "true"
	out := handle(t.Context(), c)
	if len(out.Errors) > 0 {
		t.Fatal(out.Errors)
	}
	c.Args[3] = out.Data.(fields)["result"].(map[string]any)["id"].(string)
	for _, verb := range []string{"read", "delete"} {
		c.Path = "himalaya message " + verb
		if result := handle(t.Context(), c); len(result.Errors) > 0 {
			t.Fatal(result.Errors)
		}
	}
}
