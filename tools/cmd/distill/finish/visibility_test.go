package finish

import (
	"strings"
	"testing"

	"github.com/pascalandy/nicely/internal/markdowntest"
)

func TestReaderVisibility(t *testing.T) {
	markdowntest.Cases{
		"guideProse": {Item: "[demo](page.md)", Sees: func(s string) bool { return strings.Contains(guideProse(s), "page.md") }},
		"readTasks":  {Item: "| Provider | Tasks |\n|---|---|\n| `demo` | Read files |", Sees: func(s string) bool { m := map[string]string{}; return readTasks(s, "doc", m) == nil && m["demo"] != "" }},
	}.Check(t)
}
