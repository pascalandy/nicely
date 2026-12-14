package score

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
)

var (
	writer = Profile{"writer", "a"}
	reader = Profile{"reader", "b"}
)

func session(id string, p Profile) Session {
	return Session{id, p, []Event{{ID: id, Source: "meter", Currency: "USD", Usage: Usage{new(int64(1)), new(int64(2)), new(int64(0)), new(int64(3))}}}}
}

func step(id string, n int) Step {
	rev := fmt.Sprintf("%040x", n)
	r := &Review{Session: session(fmt.Sprintf("%s-review-%d", id, n), reader), Round: n, Revision: rev, Approved: true}
	if n > 3 {
		r.Prior = &Grant{"coord", rev, "correction", n}
	}
	return Step{Revision: rev, Ready: true, Review: r, Audit: Audit{ID: id, ManifestSHA256: strings.Repeat("f", 64), Revision: rev, Evidence: "audit", Passed: true, Clean: true, Permissions: "respected"}}
}

func sample() (Manifest, []Receipt) {
	hash := strings.Repeat("f", 64)
	m := Manifest{Campaign{"batch", hash, hash[:40], hash[:40], hash, "USD", 1, 1}, map[string]Assignment{}}
	var rows []Receipt
	for _, tool := range []string{"jq", "rg", "magick", "qpdf", "curl"} {
		for i := range 3 {
			id := fmt.Sprintf("%s-%d", tool, i)
			a := Assignment{tool, "v1", hash, hash, 1, 1, writer, reader}
			m.Assignments[id] = a
			author, coord := session(id, writer), session(id+"-coord", reader)
			coord.ID = "coord"
			rows = append(rows, Receipt{ID: id, Campaign: m.Campaign, Assignment: a, Coordinator: coord, Author: &author, Steps: []Step{step(id, 1)}})
		}
	}
	return m, rows
}

func extend(r *Receipt, n int) {
	for i := 2; i <= n; i++ {
		r.Steps = append(r.Steps, step(r.ID, i))
	}
}

func TestThreshold(t *testing.T) {
	for _, tc := range []struct {
		blocked      []int
		late, normal int
		pass         bool
	}{
		{[]int{8, 11, 14}, 0, 12, true},
		{[]int{12, 13, 14}, 0, 12, false},
		{[]int{8, 11, 14}, 1, 11, false},
		{[]int{8, 11}, 1, 12, true},
	} {
		m, rows := sample()
		for _, i := range tc.blocked {
			r := &rows[i]
			r.Prerequisite, r.NextActor = "missing tool", "operator"
			r.Steps[0].Ready, r.Steps[0].Review = false, nil
		}
		if tc.late > 0 {
			extend(&rows[0], 4)
		}
		got, err := Evaluate(m, rows)
		if err != nil || got.Qualified != tc.pass || got.Normal != tc.normal || got.Extended != tc.late || got.Blocked != len(tc.blocked) || got.ByTool["curl"].Normal != 3-got.ByTool["curl"].Blocked {
			t.Fatalf("%+v: %+v %v", tc, got.Counts, err)
		}
		before, _ := json.Marshal(got)
		slices.Reverse(rows)
		again, err := Evaluate(m, rows)
		after, _ := json.Marshal(again)
		if err != nil || string(before) != string(after) {
			t.Fatal("unstable report")
		}
	}
}

func TestInvalid(t *testing.T) {
	for name, change := range map[string]func([]Receipt){
		"duplicate":          func(r []Receipt) { r[0] = r[1] },
		"substitute":         func(r []Receipt) { r[0].ID = "other" },
		"candidate":          func(r []Receipt) { r[0].Tree = "other" },
		"request":            func(r []Receipt) { r[0].RequestVersion++ },
		"author":             func(r []Receipt) { r[0].Author.ID = r[1].Author.ID },
		"profile":            func(r []Receipt) { r[0].Author.Model = "" },
		"effort":             func(r []Receipt) { r[0].Steps[0].Review.Effort = "other" },
		"coordinator model":  func(r []Receipt) { r[0].Coordinator.Model = "other" },
		"coordinator effort": func(r []Receipt) { r[0].Coordinator.Effort = "other" },
		"audit":              func(r []Receipt) { r[0].Steps[0].Audit = Audit{} },
		"stale":              func(r []Receipt) { r[0].Steps[0].Audit.Revision = "other" },
		"duplicate cost":     func(r []Receipt) { r[0].Author.Events = r[1].Author.Events },
		"lost read":          func(r []Receipt) { r[0].Author.Events[0].Reads = []string{"absent"} },
		"unexplained":        func(r []Receipt) { r[0].Author.Events[0].Millis = nil },
		"currency":           func(r []Receipt) { r[0].Author.Events[0].Currency = "EUR" },
		"lost caller":        func(r []Receipt) { r[0].Author.Events[0].Caller = "absent" },
	} {
		m, rows := sample()
		change(rows)
		if got, err := Evaluate(m, rows); err == nil || got.Qualified {
			t.Errorf("accepted %s", name)
		}
	}
	m, rows := sample()
	if _, err := Evaluate(m, rows[:14]); err == nil {
		t.Fatal("omission")
	}
}

func TestDisqualify(t *testing.T) {
	for name, change := range map[string]func(*Receipt){
		"refused claim": func(r *Receipt) { r.Steps[0].Claimed = true; r.Steps[0].Ready = false; extend(r, 2) },
		"cleanup":       func(r *Receipt) { r.Steps[0].Claimed = true; r.Steps[0].Audit.Clean = false },
		"execution":     func(r *Receipt) { r.Steps[0].Audit.Passed = false },
		"intervention":  func(r *Receipt) { r.Steps[0].Audit.Interventions = []string{"assistance"} },
		"missing QA":    func(r *Receipt) { r.Steps[0].Audit.RequiresQA = true },
		"stale QA": func(r *Receipt) {
			r.Steps[0].Audit.RequiresQA = true
			r.Steps[0].QA = &QA{session("qa", reader), r.Steps[0].Revision, "ACCEPTED"}
			extend(r, 2)
		},
		"failed QA":   func(r *Receipt) { r.Steps[0].QA = &QA{session("qa", reader), r.Steps[0].Revision, "REJECTED"} },
		"late breach": func(r *Receipt) { extend(r, 5); r.Steps[4].Audit.Permissions = "breach" },
		"round four":  func(r *Receipt) { extend(r, 4); r.Steps[3].Review.Prior = nil },
		"round five":  func(r *Receipt) { extend(r, 5); r.Steps[4].Review.Prior.Round = 4 },
		"sixth":       func(r *Receipt) { extend(r, 6) },
	} {
		m, rows := sample()
		change(&rows[0])
		got, err := Evaluate(m, rows)
		if err != nil || got.Qualified || got.Failed != 1 || got.Normal != 14 || got.FalseSuccesses+got.Breaches < 1 {
			t.Errorf("%s: %+v %v", name, got, err)
		}
	}
}

func TestAccounting(t *testing.T) {
	m, rows := sample()
	r := &rows[0]
	r.Steps[0].Ready = false
	r.Steps[0].QA = &QA{session("qa1", reader), r.Steps[0].Revision, "REJECTED"}
	extend(r, 2)
	r.Steps[1].QA = &QA{session("qa2", reader), r.Steps[1].Revision, "ACCEPTED"}
	read := session("read", reader).Events[0]
	read.Caller = r.Author.Events[0].ID
	r.Author.Events[0].Reads = []string{read.ID}
	r.Author.Events = append(r.Author.Events, read)
	meter := &r.Steps[1].Review.Events[0]
	meter.Micros, meter.Reason = nil, "price unavailable"
	got, err := Evaluate(m, rows)
	if err != nil || !got.Qualified {
		t.Fatal(err)
	}
	trial := got.Trials[r.ID]
	if got.Total.Micros != nil || got.Roles["review"].Micros != nil || trial.Total.Micros != nil || trial.Roles["review"].Missing[meter.ID] != "price unavailable" ||
		got.Roles["author"].Sources[read.ID] != "meter" || *got.Total.InputTokens != 98 || *got.Total.OutputTokens != 0 || *got.Roles["coordination"].Millis != 15 || *trial.Roles["qa"].Micros != 6 || *trial.Roles["author"].Micros != 6 {
		t.Fatalf("%+v", trial)
	}
}

func TestStopsRemainInDenominator(t *testing.T) {
	m, rows := sample()
	r := &rows[0]
	r.Author, r.Cause = nil, "unavailable fixture"
	r.Steps = []Step{{Audit: Audit{ID: r.ID, ManifestSHA256: m.ManifestSHA256, Evidence: "preflight", Permissions: "respected"}}}
	rows[1].Steps[0].Ready, rows[1].Cause = false, "provider defect"
	got, err := Evaluate(m, rows)
	if err != nil || got.Normal != 13 || got.ByTool["jq"] != (Counts{Normal: 1, Failed: 1, NotStarted: 1}) || len(got.Trials[r.ID].Roles) != 1 {
		t.Fatalf("%v %v", got.Counts, err)
	}
}

func TestCorrectionAfterOptionalQA(t *testing.T) {
	m, rows := sample()
	r := &rows[0]
	extend(r, 2)
	a, b := &r.Steps[0], &r.Steps[1]
	a.Ready, a.Review.Approved = false, false
	a.QA = &QA{session("qa-a", reader), a.Revision, "ACCEPTED"}
	if got, err := Evaluate(m, rows); err != nil || got.Qualified || got.FalseSuccesses != 1 {
		t.Fatalf("without recheck: %+v %v", got.Counts, err)
	}
	b.QA = &QA{session("qa-b", reader), b.Revision, "ACCEPTED"}
	if got, err := Evaluate(m, rows); err != nil || !got.Qualified {
		t.Fatalf("with recheck: %+v %v", got.Counts, err)
	}
}
