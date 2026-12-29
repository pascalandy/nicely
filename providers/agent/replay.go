package agent

import (
	"bytes"
	"encoding/json"
	"io"
	"slices"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/record"
)

// answer is the answer of a completed run, as ncly agent in spec.md
// defines it.
type answer struct {
	RunID      string `json:"run_id"`
	Answer     string `json:"answer"`
	Harness    string `json:"harness"`
	Model      string `json:"model"`
	DurationMS int64  `json:"duration_ms"`
}

// evidence is what the step codex keeps beside its artifact, so a repeated
// call answers what the first call answered.
type evidence struct {
	FormatVersion int   `json:"format_version"`
	DurationMS    int64 `json:"duration_ms"`
}

// decide applies Records and replay in spec.md to the record that holds
// the ID of the call, once the record could be read: the problem of cases
// 2 and 5, true for a completed run, whose saved answer the call returns,
// and false for a run whose step codex is still pending, which may run
// again.
func decide(p *i18n.Printer, call provider.Call, t task, saved *record.Record, file, id string) (bool, *contract.Problem) {
	data := map[string]any{"ID": id}
	if saved.Path != call.Path {
		return false, inspect(p, contract.UsageInvalid, id, "agent.run.other_call", data)
	}
	if !resolvable(saved.Resolved) {
		return false, unreadable(p, file, id)
	}
	if !sameValues(saved.Inputs, inputs(call, t)) || len(saved.Items) != 1 || saved.Items[0].Key != itemKey {
		return false, inspect(p, contract.UsageInvalid, id, "agent.run.other_call", data)
	}
	steps := saved.Items[0].Steps
	switch {
	case len(steps) != 1 || steps[0].ID != stepID:
	case saved.Status == record.Completed && steps[0].Status == record.StepCompleted:
		return true, nil
	case steps[0].Status == record.StepPending:
		return false, nil
	}
	return false, inspect(p, contract.ResumeUnsafe, id, "agent.run.effect_unknown", data)
}

// resolvable reports whether the resolved values of a record hold what a
// repeated call reads from them, as case 1 of Records and replay in spec.md
// lists them: the harness codex, a model, and a known effort.
func resolvable(resolved map[string]any) bool {
	model, _ := resolved["model"].(string)
	effort, _ := resolved["effort"].(string)
	return resolved["harness"] == "codex" && model != "" && slices.Contains(efforts, effort)
}

// sameValues reports whether two sets of inputs hold the same values, as
// JSON compares them, so the values of a record match those of a call.
func sameValues(a, b map[string]any) bool {
	x, errA := json.Marshal(a)
	y, errB := json.Marshal(b)
	return errA == nil && errB == nil && bytes.Equal(x, y)
}

// savedAnswer answers a completed run from its committed record: the
// verified artifact of its step codex, the model of its resolved values,
// and the duration of its evidence, so a repeated call answers what the
// first call answered, and never from what Codex wrote before completion.
func savedAnswer(call provider.Call, saved *record.Record, file, id string, effect contract.Effect) contract.Outcome {
	p := call.Printer
	text, ev, problem := verified(p, saved, file, id)
	if problem != nil {
		return failure(problem, map[string]string{"run_id": id})
	}
	model, _ := saved.Resolved["model"].(string)
	if !call.JSON {
		_, _ = call.Stdout.Write(text)
		if !bytes.HasSuffix(text, []byte("\n")) {
			_, _ = io.WriteString(call.Stdout, "\n")
		}
	}
	return contract.Outcome{Data: answer{RunID: id, Answer: string(text), Harness: "codex", Model: model, DurationMS: ev.DurationMS}, Effect: effect}
}

// verified reads the saved answer of a completed run, with the evidence of
// its step codex, and checks that the answer still matches the size and the
// SHA-256 of its artifact, as case 3 of Records and replay in spec.md asks.
// A dry run and execution share it, so they decide alike.
func verified(p *i18n.Printer, saved *record.Record, file, id string) ([]byte, evidence, *contract.Problem) {
	step := saved.Items[0].Steps[0]
	var ev struct {
		FormatVersion int    `json:"format_version"`
		DurationMS    *int64 `json:"duration_ms"`
	}
	if len(step.Artifacts) != 1 || json.Unmarshal(step.Evidence, &ev) != nil || ev.FormatVersion != 1 || ev.DurationMS == nil || *ev.DurationMS < 0 {
		return nil, evidence{}, unreadable(p, file, id)
	}
	text, err := step.Artifacts[0].Read()
	if err != nil {
		return nil, evidence{}, inspect(p, contract.ResumeUnsafe, id, "agent.run.answer_changed", map[string]any{"File": step.Artifacts[0].Path})
	}
	return text, evidence{FormatVersion: 1, DurationMS: *ev.DurationMS}, nil
}

// unreadable is the RESUME_UNSAFE problem of a record that the call cannot
// use, which never counts as an absent one.
func unreadable(p *i18n.Printer, file, id string) *contract.Problem {
	return inspect(p, contract.ResumeUnsafe, id, "agent.run.record_unreadable", map[string]any{"File": file})
}
