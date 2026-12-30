package client

import "testing"

const (
	validTime    = "Time: 1ms for 1 sentences (1000.0 sentences/sec)\n"
	validProfile = "Analyze time: 1 ms\nTesting 300 rules\nRule ID\nTotal rule time: 1 ms\n"
	validTrace   = "<S> This[DT]\n5679 rules activated for language English (US)\n"
	emptyTrace   = "5679 rules activated for language English (US)\n"
)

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
		{"check", `{"matches":[]}`, "", true, -1},
		{"check", `{"language":null,"matches":[]}`, "", true, -1},
		{"check", `{"language":{},"matches":[]}`, "", true, -1},
		{"check", `{"language":{"code":null},"matches":[]}`, "", true, -1},
		{"check", `{"language":{"code":""},"matches":[]}`, "", true, -1},
		{"check", `{"matches":null}`, "", true, -1},
		{"check", `{"language":{"code":"en"},"matches":null}`, "", true, -1},
		{"check", `{"language":{"code":"en"},"matches":[{"length":1,"message":"x","rule":{"id":"R"},"replacements":[]}]}`, "", true, -1},
		{"check", `{"language":{"code":"en"},"matches":[{"offset":0,"message":"x","rule":{"id":"R"},"replacements":[]}]}`, "", true, -1},
		{"check", `{"language":{"code":"en"},"matches":[{"offset":null,"length":1,"message":"x","rule":{"id":"R"},"replacements":[]}]}`, "", true, -1},
		{"check", `{"language":{"code":"en"},"matches":[{"offset":0,"length":null,"message":"x","rule":{"id":"R"},"replacements":[]}]}`, "", true, -1},
		{"check", `{"language":{"code":"en"},"matches":[{"offset":-1,"length":1,"message":"x","rule":{"id":"R"},"replacements":[]}]}`, "", true, -1},
		{"check", `{"language":{"code":"en"},"matches":[{"offset":0,"length":-1,"message":"x","rule":{"id":"R"},"replacements":[]}]}`, "", true, -1},
		{"check", `{"language":{"code":"en"},"matches":[{"offset":0,"length":1,"rule":{"id":"R"},"replacements":[]}]}`, "", true, -1},
		{"check", `{"language":{"code":"en"},"matches":[{"offset":0,"length":1,"message":"","rule":{"id":"R"},"replacements":[]}]}`, "", true, -1},
		{"check", `{"language":{"code":"en"},"matches":[{"offset":0,"length":1,"message":"x","replacements":[]}]}`, "", true, -1},
		{"check", `{"language":{"code":"en"},"matches":[{"offset":0,"length":1,"message":"x","rule":{},"replacements":[]}]}`, "", true, -1},
		{"check", `{"language":{"code":"en"},"matches":[{"offset":0,"length":1,"message":"x","rule":{"id":""},"replacements":[]}]}`, "", true, -1},
		{"check", `{"language":{"code":"en"},"matches":[{"offset":0,"length":1,"message":"x","rule":{"id":"R"},"replacements":null}]}`, "", true, -1},
		{"check", `{"language":{"code":"en"},"matches":[{"offset":0,"length":1,"message":"x","rule":{"id":"R"},"replacements":[{}]}]}`, "", true, -1},
		{"check", `{"language":{"code":"en"},"matches":[{"offset":0,"length":1,"message":"x","rule":{"id":"R"},"replacements":[{"value":null}]}]}`, "", true, -1},
		{"check", `{"language":{"code":"en"},"matches":[{"offset":0,"length":1,"message":"x","rule":{"id":"R"},"replacements":[{"value":""}]}]}`, "", true, 1},
		{"tags", "<S> An[DT] example[NN]", "", true, 1},
		{"tags", "", "", false, 0},
		{"tags", "", "", true, -1},
		{"tags", "   \n", "", true, -1},
		{"tags", "garbage", "", false, -1},
		{"unknown", validTime + "Unknown words: []\n", "", true, 0},
		{"unknown", validTime + "Unknown words: [abc, xyz]\n", "", true, 2},
		{"unknown", "Unknown words: [abc]\n", "", true, -1},
		{"unknown", validTime, "", true, -1},
		{"unknown", validTime + "Unknown words: [abc]\ntrailing", "", true, -1},
		{"profile", validProfile, "", true, 300},
		{"profile", "Testing 300 rules\nRule ID\nTotal rule time: 1 ms\n", "", true, -1},
		{"profile", "Analyze time: 1 ms\nTesting rules\nRule ID\nTotal rule time: 1 ms\n", "", true, -1},
		{"profile", "Analyze time: 1 ms\nTesting 300 rules\nTotal rule time: 1 ms\n", "", true, -1},
		{"profile", "Analyze time: 1 ms\nTesting 300 rules\nRule ID\n", "", true, -1},
		{"profile", validProfile + "trailing", "", true, -1},
		{"apply", "été", "", true, 3},
		{"apply", "", "", false, 0},
		{"apply", "", "", true, -1},
		{"lines", "", "", true, 0},
		{"lines", "1.) Line 1, column 2, Rule ID: ABC\n", "", true, 1},
		{"lines", "truncated output", "", true, -1},
		{"tree", validTime, "", true, 0},
		{"tree", "User text Time: tomorrow\n", "", true, -1},
		{"tree", validTime + "truncated", "", true, -1},
		{"bitext", "1.) Line 1, column 2, Rule ID: ABC\n" + validTime, "", true, 1},
		{"bitext", "User text Time: tomorrow\n", "", true, -1},
		{"bitext", validTime + "truncated", "", true, -1},
		{"detect", "User text Time: tomorrow\n", "Using English for file note\n", true, -1},
		{"detect", validTime + "truncated", "Using English for file note\n", true, -1},
		{"analyze", validTime, validTrace, true, 0},
		{"analyze", validTime, emptyTrace, false, 0},
		{"analyze", validTime, emptyTrace, true, -1},
		{"analyze", validTime, "<S> This[DT]\n", true, -1},
		{"analyze", validTime, validTrace + "truncated", true, -1},
		{"analyze", "User text Time: tomorrow\n", validTrace, true, -1},
		{"analyze", validTime + "truncated", validTrace, true, -1},
		{"analyze", validTime, "\xff\n" + validTrace, true, -1},
	} {
		result, ok := decode(tc.mode, tc.text, tc.detail, tc.hasText)
		if ok != (tc.count >= 0) || ok && result.Count != tc.count {
			t.Errorf("%s %q (hasText=%v): got %+v, valid %v", tc.mode, tc.text, tc.hasText, result, ok)
		}
	}
}

func TestMatchDetails(t *testing.T) {
	const text = `{"language":{"code":"en-US"},"matches":[{"offset":5,"length":5,"message":"Repeated word","rule":{"id":"REPEAT"},"replacements":[{"value":"is"},{"value":""}]}]}`
	result, ok := decode("check", text, "", true)
	if !ok || len(result.Matches) != 1 {
		t.Fatal(result)
	}
	m := result.Matches[0]
	if m.Offset != 5 || m.Length != 5 || m.Rule.ID != "REPEAT" || len(m.Replacements) != 2 || m.Replacements[0].Value != "is" || m.Replacements[1].Value != "" {
		t.Fatal(m)
	}
	if _, ok := decode("check", `{"language":{"code":"en"},"matches":[{}]}`, "", true); ok {
		t.Fatal("accepted incomplete match")
	}
}

func TestSummaries(t *testing.T) {
	r, ok := decode("unknown", "Unknown words: [a, b]\n"+validTime+"Unknown words: [xyz]\n", "", true)
	if !ok || r.Count != 1 {
		t.Fatal(r)
	}
	r, ok = decode("detect", validTime, "Working on notes...\nUsing English (US) for file notes\n", true)
	if !ok || r.Language != "English (US)" {
		t.Fatal(r)
	}
	if _, ok := decode("detect", validTime, "", true); ok {
		t.Fatal("missing language")
	}
}
