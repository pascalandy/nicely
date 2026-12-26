package client

import "testing"

func TestRender(t *testing.T) {
	for mode, s := range map[string]string{
		"json":  "[{\"title\":\"A\",\"type\":\"to-do\",\"uuid\":\"abc\"}]\n",
		"csv":   "uuid;title\r\nabc;A\r\n\n",
		"opml":  "<opml><body><outline text=\"A\"/></body></opml>\n",
		"gantt": "gantt\n  dateFormat  YYYY-MM-DD\n  title       Things To-Dos\n  excludes    weekends\n  section Anytime\n    A :milestone, 2030-01-01, 1h\n\n",
	} {
		r := Result{Count: 1}
		if !r.decode(mode, []byte(s), "todos") || r.Content != s || r.Count != 1 {
			t.Errorf("valid %s rejected", mode)
		}
		for _, bad := range []string{"", "null\n", s[:len(s)/2] + "\n", s[:len(s)-1]} {
			if r.decode(mode, []byte(bad), "todos") {
				t.Errorf("accepted %s %q", mode, bad)
			}
		}
	}
}
