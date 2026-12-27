package img2pdf

import (
	"os"
	"testing"

	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestDamageGuard(t *testing.T) {
	whole, err := os.ReadFile(data(t, "wide.png"))
	if err != nil {
		t.Fatal(err)
	}
	providertest.DamagedFile(t, Provider, "img2pdf convert", whole, func(t *testing.T, b []byte) providertest.FileCase {
		tool(t, "")
		dir := t.TempDir()
		writeFile(t, dir+"/wide.png", string(b))
		return providertest.FileCase{Call: newCall(t, "convert", nil, dir+"/out.pdf", dir+"/wide.png"), Protected: []string{dir}, AllowTrailing: "img2pdf accepts bytes after the PNG end chunk"}
	})
}
