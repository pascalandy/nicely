package whispercpp

import (
	"os"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestDamageGuard(t *testing.T) {
	providertest.DamagedFile(t, Provider, "whispercpp text", []byte(recording), func(t *testing.T, b []byte) providertest.FileCase {
		c, dir := setup(t, reply+`echo Salut > "$2.txt"`)
		if err := os.WriteFile(c.Args[0], b, 0o600); err != nil {
			t.Fatal(err)
		}
		return providertest.FileCase{Call: c, Protected: []string{dir}, Refusal: contract.Verdict{Lead: "WHISPERCPP_INPUT_INVALID", Exit: 2}}
	})
}
