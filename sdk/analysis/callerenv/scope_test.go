package callerenv

import (
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"
)

func TestOwnedPathBoundaries(t *testing.T) {
	const base = "github.com/pascalandy/nicely/sdk/"
	dir, cleanup, err := analysistest.WriteFiles(map[string]string{
		base + "providerrepo/child/env.go": `package child
import "os"
func NewOwnedRun() { _ = os.Environ() } // want "os.Environ"
`,
		base + "providertestx/env.go": `package providertestx
import "os"
func other() { _ = os.Environ() }
`,
		base + "providertest/guard/env.go": `package guard
import "os"
func stage() { _ = os.Environ() }
func other() { _ = os.Environ() } // want "os.Environ"
`,
		base + "providertest/fake/env.go": `package fake
import "syscall"
func run() { _ = syscall.Environ() }
func other() { _ = syscall.Environ() } // want "syscall.Environ"
`,
		base + "providertest/guard/child/env.go": `package child
import "os"
func stage() { _ = os.Environ() } // want "os.Environ"
`,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(cleanup)
	analysistest.Run(t, dir, Analyzer, base+"providerrepo/child", base+"providertestx",
		base+"providertest/guard", base+"providertest/fake", base+"providertest/guard/child")
}
