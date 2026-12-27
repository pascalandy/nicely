package client

import "testing"

func TestReports(t *testing.T) {
	for _, tc := range []struct {
		mode, text string
		count      int
	}{
		{"languages", "en English\nfr French\n", 2},
		{"languages", "garbage", -1},
		{"check", `{"language":{"code":"en"},"matches":[]}`, 0},
		{"check", `{"matches":null}`, -1},
		{"tags", "<S> An[DT] example[NN]", 1},
		{"unknown", "Unknown words: []", 0},
		{"unknown", "Unknown words: [abc, xyz]", 2},
		{"profile", "Testing 300 rules", 300},
		{"profile", "Testing rules", -1},
		{"apply", "été", 3},
		{"lines", "", 0},
		{"tree", "Time: 30 ms", 0},
		{"bitext", "1.) Line 1, column 2, Rule ID: ABC", 1},
		{"detect", "unexpected", -1},
		{"analyze", "Time: 1 ms", 0},
	} {
		result, ok := decode(tc.mode, tc.text, "trace")
		if ok != (tc.count >= 0) || ok && result.Count != tc.count {
			t.Errorf("%s %q: got %+v, valid %v", tc.mode, tc.text, result, ok)
		}
	}
}

func TestMatchDetails(t *testing.T) {
	const text = `{"language":{"code":"en-US"},"matches":[{"offset":5,"length":5,"message":"Repeated word","rule":{"id":"REPEAT"},"replacements":[{"value":"is"}]}]}`
	result, ok := decode("check", text, "")
	if !ok || len(result.Matches) != 1 {
		t.Fatal(result)
	}
	m := result.Matches[0]
	if m.Offset != 5 || m.Length != 5 || m.Rule.ID != "REPEAT" || len(m.Replacements) != 1 || m.Replacements[0].Value != "is" {
		t.Fatal(m)
	}
	if _, ok := decode("check", `{"language":{"code":"en"},"matches":[{}]}`, ""); ok {
		t.Fatal("accepted incomplete match")
	}
}

func TestSummaries(t *testing.T) {
	r, ok := decode("unknown", "Unknown words: [a, b]\nTime: 1 ms\nUnknown words: [xyz]\n", "")
	if !ok || r.Count != 1 {
		t.Fatal(r)
	}
	r, ok = decode("detect", "Time: 1 ms", "Working on notes...\nUsing English (US) for file notes\n")
	if !ok || r.Language != "English (US)" {
		t.Fatal(r)
	}
	if _, ok := decode("detect", "Time: 1 ms", ""); ok {
		t.Fatal("missing language")
	}
}
