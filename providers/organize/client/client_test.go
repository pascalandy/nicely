package client

import "testing"

func TestReport(t *testing.T) {
	const start = "{\"type\":\"START\",\"simulate\":true}\n"
	const end = `{"type":"REPORT","success_count":1,"error_count":0}`
	for _, bad := range []string{start, end, start + "{}", start + end + "\n{}", start + `{"type":"REPORT","error_count":1,"success_count":0}`, start + `{"type":"REPORT","error_count":0,"success_count":1,"fail":true}`} {
		if _, ok := report(bad, true); ok {
			t.Errorf("accepted %q", bad)
		}
	}
	if r, ok := report(start+end, true); !ok || r.Count != 1 {
		t.Fatal(r)
	}
}
