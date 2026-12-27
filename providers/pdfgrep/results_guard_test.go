package pdfgrep

import (
	"strings"
	"testing"

	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestResultsGuard(t *testing.T) {
	items := []string{`printf 'a.pdf\0001\n'`, `printf 'b.pdf\0001\n'`}
	providertest.RequiresAll(t, Provider, "pdfgrep count", items, func(t *testing.T, results []string) providertest.FileCase {
		dir := files(t)
		tool(t, strings.Join(results, "\n")+"\nexit 0")
		return providertest.FileCase{Call: newCall(t, "count", nil, nil, "x", "a.pdf", "b.pdf"), Protected: []string{dir}}
	})
}
