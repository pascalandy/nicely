package jpegoptim

import (
	"os"
	"testing"

	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestDamageGuard(t *testing.T) {
	whole, err := os.ReadFile("testdata/optimal.jpg")
	if err != nil {
		t.Fatal(err)
	}
	providertest.DamagedFile(t, Provider, "jpegoptim optimize", whole, func(t *testing.T, b []byte) providertest.FileCase {
		dir := place(t, "photo.jpg")
		if err := os.WriteFile(dir+"/result.jpg", b, 0o600); err != nil {
			t.Fatal(err)
		}
		fake(t, answers(t, dir+"/result.jpg"))
		return providertest.FileCase{Call: call(t, "optimize", nil, dir+"/photo.jpg", dir+"/out.jpg"), Protected: []string{dir}}
	})
}
