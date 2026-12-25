package client

import "testing"

func TestExpression(t *testing.T) {
	for want, words := range map[string][]string{
		`description.contains:report description.contains:café`: {"report", "café"},
		`project:"Home Work" +shop`:                             {"project:Home Work", "+shop"},
		`( description.contains:a or description.contains:b )`:  {"(", "a", "or", "b", ")"},
		`due < tomorrow`: {"due", "<", "tomorrow"},
		`1 deadbeef`:     {"1", "deadbeef"},
		`due < eom`:      {"due < eom"},
	} {
		if got := expression(words); got != want {
			t.Errorf("%q, want %q", got, want)
		}
	}
}
