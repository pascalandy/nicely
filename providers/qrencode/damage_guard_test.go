package qrencode

import (
	"bytes"
	"os"
	"testing"

	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestDamageGuard(t *testing.T) {
	whole, err := os.ReadFile("client/testdata/micro.SVG")
	if err != nil {
		t.Fatal(err)
	}
	whole = bytes.TrimSpace(whole)
	providertest.DamagedFile(t, Provider, "qrencode micro", whole, func(t *testing.T, data []byte) providertest.FileCase {
		dir := t.TempDir()
		file := t.TempDir() + "/image.svg"
		if err := os.WriteFile(file, data, 0o600); err != nil {
			t.Fatal(err)
		}
		t.Setenv("FAKE_SVG", file)
		tool(t, `if [ "$type" = SVG ]; then /bin/cat "$FAKE_SVG" > "$out"; exit $?; fi`)
		return providertest.FileCase{Call: newCall(t, "micro", small("format", "svg"), dir+"/out.svg"), Protected: []string{dir}}
	})
}
