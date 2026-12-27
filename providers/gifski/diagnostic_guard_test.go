package gifski

import (
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestDiagnosticGuard(t *testing.T) {
	providertest.Diagnostic(t, Provider, "gifski convert", providertest.ToolError{Message: "error: invalid code in LZW stream", Want: contract.Verdict{Lead: "GIFSKI_VIDEO_INVALID", Exit: 2}}, func(t *testing.T, message string) providertest.FileCase {
		dir := t.TempDir()
		data := moving(t, 40, 30, 0, 5, 5)
		tool(t, "echo '"+message+"' >&2; exit 1", data)
		return providertest.FileCase{Call: call(t, "convert", nil, put(t, dir+"/in.gif", data), dir+"/out.gif"), Protected: []string{dir}}
	})
}
