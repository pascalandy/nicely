package client

import "testing"

func TestBinaryFormats(t *testing.T) {
	for _, f := range []string{"xlsx", "parquet", "arrow", "npy"} {
		r := Request{Format: f, Rows: [][]string{{"name", "count"}, {"Quartz", "37"}}}
		if !r.canSave() {
			t.Errorf("refused %s", f)
		}
		r.Rows[1][0] = "=1+2"
		if f == "xlsx" && r.canSave() {
			t.Error("accepted formula")
		}
	}
}
