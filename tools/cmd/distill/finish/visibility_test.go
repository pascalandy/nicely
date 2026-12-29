package finish

import (
	"strings"
	"testing"

	"github.com/pascalandy/nicely/internal/markdowntest"
	"github.com/pascalandy/nicely/sdk/contract"
)

func TestReaderVisibility(t *testing.T) {
	markdowntest.Cases{
		"checkSkill": {Item: "`ncly demo missing`", Sees: func(s string) bool { return len(checkSkill(s, contract.Manifest{Domain: "demo"})) > 0 }},
		"guideProse": {Item: "[demo](page.md)", Sees: func(s string) bool { return strings.Contains(guideProse(s), "page.md") }},
		"readTasks":  {Item: "| Provider | Tasks |\n|---|---|\n| `demo` | Read files |", Sees: func(s string) bool { m := map[string]string{}; return readTasks(s, "doc", m) == nil && m["demo"] != "" }},
	}.Check(t)
}
