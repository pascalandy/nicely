package client

import "testing"

func TestDecode(t *testing.T) {
	for _, tc := range []struct {
		job, good, bad string
		count          int
	}{
		{"count", "a\x002\n", "a\x002", 2},
		{"matching", "a\nb\x00", "a", 1},
		{"types", "pdf: *.pdf\n", "pdf\n", 1},
		{"adapters", "Adapters:\n - **zip**\n", "Adapters:\n - **zip\n", 1},
		{"schema", `{"title":"rga configuration","properties":{"cache":{}}}`, `{"properties":{}}`, 1},
		{"search", "{\"type\":\"begin\",\"data\":{\"path\":{\"text\":\"a\"}}}\n" +
			"{\"type\":\"match\",\"data\":{\"path\":{\"text\":\"a\"},\"lines\":{\"text\":\"alpha\"},\"line_number\":1}}\n" +
			"{\"type\":\"end\"}\n" +
			"{\"type\":\"summary\",\"data\":{\"stats\":{\"matched_lines\":1,\"matches\":1,\"searches\":1,\"bytes_searched\":5}}}\n", "{\"type\":\"summary\"}\n", 1},
	} {
		if r, ok := decode(tc.job, tc.good, 0); !ok || r.Count != tc.count {
			t.Errorf("%s: %+v", tc.job, r)
		}
		if _, ok := decode(tc.job, tc.bad, 0); ok {
			t.Errorf("%s accepted malformed output", tc.job)
		}
	}
}
