package client

import "testing"

func TestReports(t *testing.T) {
	for _, tc := range []struct {
		mode, text, detail string
		hasText            bool
		count              int
	}{
		{"languages", "en English\nfr French\n", "", false, 2},
		{"languages", "garbage", "", false, -1},
		{"languages", "", "", false, -1},
		{"check", `{"language":{"code":"en"},"matches":[]}`, "", true, 0},
		{"check", `{"matches":null}`, "", true, -1},
		{"check", `{"language":{"code":"en"},"matches":null}`, "", true, -1},
		{"check", `{"language":{"code":""},"matches":[]}`, "", true, -1},
		{"check", `{"language":{"code":"en"},"matches":[{"offset":-1,"length":1,"message":"x","rule":{"id":"R"},"replacements":[]}]}`, "", true, -1},
		{"check", `{"language":{"code":"en"},"matches":[{"offset":0,"length":-1,"message":"x","rule":{"id":"R"},"replacements":[]}]}`, "", true, -1},
		{"check", `{"language":{"code":"en"},"matches":[{"offset":0,"length":1,"message":"","rule":{"id":"R"},"replacements":[]}]}`, "", true, -1},
		{"check", `{"language":{"code":"en"},"matches":[{"offset":0,"length":1,"message":"x","rule":{"id":""},"replacements":[]}]}`, "", true, -1},
		{"check", `{"language":{"code":"en"},"matches":[{"offset":0,"length":1,"message":"x","rule":{"id":"R"},"replacements":null}]}`, "", true, -1},
		{"tags", "<S> An[DT] example[NN]", "", true, 1},
		{"tags", "", "", false, 0},
		{"tags", "", "", true, -1},
		{"tags", "   \n", "", true, -1},
		{"tags", "garbage", "", false, -1},
		{"unknown", "Unknown words: []", "", true, 0},
		{"unknown", "Unknown words: [abc, xyz]", "", true, 2},
		{"unknown", "1.) Line 1, column 2, Rule ID: ABC\nTime: 1 ms\n", "", true, -1},
		{"profile", "Testing 300 rules", "", true, 300},
		{"profile", "Testing rules", "", true, -1},
		{"apply", "été", "", true, 3},
		{"apply", "", "", false, 0},
		{"apply", "", "", true, -1},
		{"lines", "", "", true, 0},
		{"lines", "1.) Line 1, column 2, Rule ID: ABC\n", "", true, 1},
		{"lines", "truncated output", "", true, -1},
		{"tree", "Time: 30 ms", "", true, 0},
		{"tree", "1.) Line 1, column 2, Rule ID: ABC\n", "", true, -1},
		{"bitext", "1.) Line 1, column 2, Rule ID: ABC\nTime: 10 ms\n", "", true, 1},
		{"bitext", "1.) Line 1, column 2, Rule ID: ABC\n", "", true, -1},
		{"detect", "unexpected", "Using English for file note\n", true, -1},
		{"detect", "1.) Line 1, column 2, Rule ID: ABC\n", "Using English for file note\n", true, -1},
		{"analyze", "Time: 1 ms", "trace", true, 0},
		{"analyze", "1.) Line 1, column 2, Rule ID: ABC\n", "trace", true, -1},
		{"analyze", "Time: 1 ms", "\xff", true, -1},
	} {
		result, ok := decode(tc.mode, tc.text, tc.detail, tc.hasText)
		if ok != (tc.count >= 0) || ok && result.Count != tc.count {
			t.Errorf("%s %q (hasText=%v): got %+v, valid %v", tc.mode, tc.text, tc.hasText, result, ok)
		}
	}
}

func TestMatchDetails(t *testing.T) {
	const text = `{"language":{"code":"en-US"},"matches":[{"offset":5,"length":5,"message":"Repeated word","rule":{"id":"REPEAT"},"replacements":[{"value":"is"}]}]}`
	result, ok := decode("check", text, "", true)
	if !ok || len(result.Matches) != 1 {
		t.Fatal(result)
	}
	m := result.Matches[0]
	if m.Offset != 5 || m.Length != 5 || m.Rule.ID != "REPEAT" || len(m.Replacements) != 1 || m.Replacements[0].Value != "is" {
		t.Fatal(m)
	}
	if _, ok := decode("check", `{"language":{"code":"en"},"matches":[{}]}`, "", true); ok {
		t.Fatal("accepted incomplete match")
	}
}

func TestSummaries(t *testing.T) {
	r, ok := decode("unknown", "Unknown words: [a, b]\nTime: 1 ms\nUnknown words: [xyz]\n", "", true)
	if !ok || r.Count != 1 {
		t.Fatal(r)
	}
	r, ok = decode("detect", "Time: 1 ms", "Working on notes...\nUsing English (US) for file notes\n", true)
	if !ok || r.Language != "English (US)" {
		t.Fatal(r)
	}
	if _, ok := decode("detect", "Time: 1 ms", "", true); ok {
		t.Fatal("missing language")
	}
}
