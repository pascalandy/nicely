package hunspell

import (
	"testing"

	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestWriterGuard(t *testing.T) {
	providertest.CompetingWriter(t, Provider, "hunspell fix", "out.txt", func(t *testing.T, output, action string) provider.Call {
		fake(t, versionLine, loaded, action+corrects)
		return provider.Call{Path: "hunspell fix", Args: []string{write(t, t.TempDir()+"/in.txt", "wrld\n"), output}, Printer: testPrinter(t)}
	})
}
