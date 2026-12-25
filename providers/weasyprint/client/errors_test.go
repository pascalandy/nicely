package client

import (
	"testing"
)

func TestLosses(t *testing.T) {
	for line, want := range map[string]Losses{
		"ERROR: Failed to load stylesheet at file:///a.css: URLError: x":                                               {Missing: 1},
		"ERROR: Failed to load stylesheet at http://a/b.css: ValueError: URI uses disallowed protocol: http://a/b.css": {Remote: 1},
		"ERROR: Failed to load image at 'file:///a.png': ":                                                             {Missing: 1},
		"ERROR: Failed to load image at 'http://a/b.png': ValueError: URI uses disallowed protocol: http://a/b.png":    {Remote: 1},
		"ERROR: Failed to load attachment: URLError: x":                                                                {Missing: 1},
		"ERROR: Failed to load attachment: ValueError: URI uses disallowed protocol: http://a/b":                       {Remote: 1},
		"ERROR: Failed to load inline SVG: x":                                                                          {Missing: 1},
		"ERROR: Failed to render SVG image file:///a.html":                                                             {Missing: 1},
		"ERROR: Unsupported stylesheet type text/plain for file:///a.txt":                                              {Missing: 1},
		"WARNING: Font-face 'F' cannot be loaded":                                                                      {Missing: 1},
		`ERROR: Missing required "lang" attribute at the root of the document`:                                         {Accessibility: 1},
		`ERROR: Image "a.png" has no required alt description`:                                                         {Accessibility: 1},
		"ERROR: No anchor #no for internal URI reference":                                                              {Warnings: 1},
		"WARNING: Ignored `a:: URI uses disallowed protocol: ` at 1:3, unknown property.":                              {Warnings: 1},
		"Fontconfig error: Cannot load default config file: No such file: (null)":                                      {},
	} {
		if got := countLosses([]byte(line + "\n" + line)); got != (Losses{2 * want.Missing, 2 * want.Remote, 2 * want.Accessibility, 2 * want.Warnings}) {
			t.Errorf("%s: %+v", line, got)
		}
	}
}
