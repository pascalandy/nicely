package beancount

import (
	"testing"

	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestDamageGuard(t *testing.T) {
	report := []byte("ERROR: Invalid directory 'docs/Assets/Bank': no corresponding account 'Assets:Bank'\n")
	providertest.DamagedFile(t, Provider, "beancount directories", report, func(t *testing.T, b []byte) providertest.FileCase {
		dir, bin := t.TempDir(), t.TempDir()
		file(t, dir+"/ledger.bean", "2020-01-01 open Assets:Cash USD\n")
		file(t, bin+"/report", string(b))
		const version = "#!/bin/sh\nif [ \"$1\" = --version ]; then echo 'Beancount 3.2.3'; exit 0; fi\n"
		file(t, bin+"/bean-check", version+"echo '{\"errors\":[]}'\n")
		file(t, bin+"/bean-doctor", version+"/bin/cat \"$PATH/report\"\n")
		t.Setenv("PATH", bin)
		return providertest.FileCase{
			Call:       call(t, "directories", dir+"/ledger.bean", dir),
			Protected:  []string{dir},
			AllowEmpty: "bean-doctor prints no diagnostics when all directories match accounts",
		}
	})
}
