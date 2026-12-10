package qpdf

import (
	"os"
	"testing"
)

func TestLiveInputFailures(t *testing.T) {
	l := newLive(t)
	args := []string{"qpdf", "pdf", "write", "--input", l.path("source.pdf"), "--output", l.path("invalid-call.pdf")}
	for _, options := range [][]string{
		{"--split-pages", "1"}, {"--split-pages", "0"}, {"--jpeg-quality", "101"}, {"--ii-min-bytes", "-1"}, {"--oi-min-area", "-1"}, {"--oi-min-width", "-1"}, {"--oi-min-height", "-1"}, {"--keep-files-open-threshold", "-1"}, {"--min-version", "x"}, {"--force-version", "x"}, {"--label", "x"}, {"--export-json", "--json-object", "x"}, {"--parser-max-nesting", "-1"}, {"--encrypt"}, {"--replace-input", "--force"},
	} {
		l.failure("USAGE_INVALID", 2, append(args[:len(args):len(args)], options...)...)
	}
	for _, flag := range []string{"remove-acroform", "remove-info", "remove-metadata", "remove-page-labels", "remove-restrictions", "remove-structure", "remove-attachment"} {
		options := []string{"--" + flag}
		if flag == "remove-attachment" {
			options = append(options, "fixture")
		}
		l.failure("CONFIRMATION_REQUIRED", 2, append(args[:len(args):len(args)], options...)...)
	}
	for name, value := range map[string]string{"object": "{}", "empty": "[]", "unknown": "[{\"file\":\"source.pdf\",\"rang\":\"1\"}]", "trailing": "[] {}", "null": "null"} {
		file := l.file(name+".json", []byte(value))
		l.failure("USAGE_INVALID", 2, append(args[:len(args):len(args)], "--pages-file", file)...)
	}
	tooMany := make([]map[string]string, 1001)
	list := l.jsonFile("too-many.json", tooMany)
	l.failure("USAGE_INVALID", 2, append(args[:len(args):len(args)], "--pages-file", list)...)
	newline := l.file("newline\n.pdf", fixturePDF())
	l.failure("USAGE_INVALID", 2, "qpdf", "pdf", "count", "--input", newline)
	if err := os.Mkdir(l.path("folder"), 0o700); err != nil {
		t.Fatal(err)
	}
	l.failure("USAGE_INVALID", 2, "qpdf", "pdf", "count", "--input", l.path("folder"))
	for _, output := range []string{"-", l.path("folder"), l.path("missing/out.pdf")} {
		l.failure("USAGE_INVALID", 2, "qpdf", "pdf", "write", "--input", l.path("source.pdf"), "--output", output)
	}
	l.failure("USAGE_INVALID", 2, "qpdf", "pdf", "write", "--input", l.path("source.pdf"), "--output-dir", l.path("split"), "--replace-input", "--force")
	l.file("existing.txt", []byte("keep"))
	l.failure("CONFIRMATION_REQUIRED", 2, "qpdf", "attachment", "extract", "--input", l.path("source.pdf"), "--key", "fixture", "--output", l.path("existing.txt"))
}
