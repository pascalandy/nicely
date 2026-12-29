package taskwarrior

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/pascalandy/nicely/providers/taskwarrior/client"
	"github.com/pascalandy/nicely/sdk/command"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/record"
)

// The one item and the one step of a recorded create. task cannot take a UUID from the caller, so a repeat would add a second task.
const itemKey, stepID = "task", "create"

// evidence keeps the answer, so a repeated call answers what the first call answered.
type evidence struct {
	FormatVersion int             `json:"format_version"`
	Answer        json.RawMessage `json:"answer"`
}

func nclyVersion() string {
	if v := os.Getenv("NCLY_VERSION"); v != "" {
		return v
	}
	return command.ModuleVersion()
}

// stated gives what the call says, so that one run ID never names two different calls.
func stated(call provider.Call) map[string]any {
	in := map[string]any{"args": call.Args}
	for key, value := range call.Flags {
		switch key {
		case "dry-run", "run-id", "force":
		case "data", "taskrc":
			if full, err := filepath.Abs(value); err == nil {
				value = full
			}
			in[key] = value
		default:
			in[key] = value
		}
	}
	for key, list := range call.Lists {
		in[key] = list
	}
	return in
}

// create adds tasks with add, log, or duplicate, and records the run.
func create(verb string) provider.Handler {
	return func(ctx context.Context, call provider.Call) contract.Outcome {
		id, given := call.Flags["run-id"]
		if given && !record.ValidID(id) {
			return failure(call, &client.InvalidError{Hint: "run_id", Detail: id})
		}
		runs, problem := record.Runs(call.Printer)
		if problem != nil {
			return contract.Outcome{Errors: []contract.Problem{*problem}}
		}
		dry := on(call, "dry-run")
		if !given {
			id = record.NewID(time.Now())
		}
		saved, refused := peek(call, runs, id, given)
		if refused != nil {
			return *refused
		}
		api, agreed, where := client.Client{Manifest: manifest}, false, ""
		if dry {
			var err error
			if where, err = api.Folder(ctx, call, place(call)); err != nil {
				return failure(call, err)
			}
		}
		if saved != nil && dry {
			return planned(call, saved, where, "reuse")
		}
		if saved != nil {
			saved["run_id"] = id
			return answer(call, saved)
		}
		work := func(rehearse bool) func(bool) (any, error) {
			return func(force bool) (any, error) {
				w := target(call, force || agreed)
				w.Dry, agreed = rehearse, force || agreed
				return creation(ctx, call, api, verb, w)
			}
		}
		res, stop := agree(ctx, call, work(true))
		if stop != nil {
			return *stop
		}
		if dry {
			data, err := created(res)
			if err != nil {
				return failure(call, err)
			}
			return planned(call, data, where, "run")
		}
		return execute(ctx, call, runs, id, func() (any, error) { return work(false)(agreed) })
	}
}

func creation(ctx context.Context, call provider.Call, api client.Client, verb string, w client.Write) (any, error) {
	text := ""
	if verb != "duplicate" {
		if text = call.Args[0]; strings.TrimSpace(text) == "" {
			return nil, &client.InvalidError{Hint: "text", Detail: text}
		}
	}
	want, words, err := mods(ctx, call, api, text)
	if err != nil {
		return nil, err
	}
	if verb == "duplicate" {
		return api.Change(ctx, call, w, client.Change{Verb: verb, Filter: call.Args, Mods: words, Scoped: true, Want: want})
	}
	return api.Create(ctx, call, w, verb, words, want)
}

// created adds what the attributes did to the first task: its urgency, and whether it repeats, waits, or expires.
func created(res any) (fields, error) {
	data, err := object(res)
	if err != nil {
		return nil, err
	}
	list, _ := data["tasks"].([]any)
	data["urgency"], data["recurring"], data["waiting"], data["expires"] = json.Number("0"), false, false, false
	for _, item := range list {
		t, _ := item.(map[string]any)
		if status := t["status"]; status != nil {
			data["urgency"], data["recurring"], data["waiting"], data["expires"] = t["urgency"], status == "recurring", t["wait"] != nil, t["until"] != nil
			break
		}
	}
	return data, nil
}

func planned(call provider.Call, data fields, where, action string) contract.Outcome {
	runs := action == "run"
	data["dry_run"] = true
	data["plan"] = []fields{{
		"key": itemKey, "output": where, "steps": []fields{{"id": stepID, "action": action}},
		"effects": map[string]bool{"user_writes": runs, "network": false, "paid": false},
	}}
	data["pending_checks"] = []provider.PendingCheck{}
	if runs {
		data["pending_checks"] = pending(call)
	}
	provider.PrintLine(call, call.Printer.T("taskwarrior.text.plan"))
	show(call, data)
	return contract.Outcome{Data: data}
}

// inspect is a problem of the record. Its next command shows the run before anything else.
func inspect(call provider.Call, code contract.Code, id, reason string) contract.Outcome {
	out := provider.Fail(call, code, "taskwarrior.run."+reason, "taskwarrior.run.hint", fields{"ID": id})
	out.Errors[0].Next = []string{"ncly", "run", "view", id}
	out.Data = map[string]string{"run_id": id}
	return out
}

// peek reads the record of a run ID that the caller chose. It gives the saved answer of a completed run.
func peek(call provider.Call, runs record.Store, id string, given bool) (fields, *contract.Outcome) {
	if !given {
		return nil, nil
	}
	active, err := runs.Active(id)
	if err != nil {
		out := inspect(call, contract.Runtime, id, "unsaved")
		return nil, &out
	}
	if active {
		out := inspect(call, contract.Temporary, id, "busy")
		return nil, &out
	}
	saved, err := runs.Read(id)
	if err != nil {
		out := inspect(call, contract.ResumeUnsafe, id, "unreadable")
		return nil, &out
	}
	return decide(call, saved, id)
}

// decide applies Run IDs of the contract to a saved record. It gives nothing for a run that can still start.
func decide(call provider.Call, saved *record.Record, id string) (fields, *contract.Outcome) {
	stop := func(code contract.Code, reason string) (fields, *contract.Outcome) {
		out := inspect(call, code, id, reason)
		return nil, &out
	}
	if saved == nil {
		return nil, nil
	}
	mine, errMine := json.Marshal(stated(call))
	old, errOld := json.Marshal(saved.Inputs)
	if errMine != nil || errOld != nil || saved.Path != call.Path || !bytes.Equal(mine, old) || len(saved.Items) != 1 || saved.Items[0].Key != itemKey {
		return stop(contract.UsageInvalid, "other_call")
	}
	steps := saved.Items[0].Steps
	if len(steps) != 1 || steps[0].ID != stepID {
		return stop(contract.ResumeUnsafe, "unreadable")
	}
	switch {
	case steps[0].Status == record.StepPending:
		return nil, nil
	case saved.Status == record.Completed && steps[0].Status == record.StepCompleted:
		var ev evidence
		if json.Unmarshal(steps[0].Evidence, &ev) != nil || ev.FormatVersion != 1 {
			return stop(contract.ResumeUnsafe, "unreadable")
		}
		data, err := object(ev.Answer)
		if err != nil || data == nil {
			return stop(contract.ResumeUnsafe, "unreadable")
		}
		return data, nil
	}
	return stop(contract.ResumeUnsafe, "unknown")
}

// execute records the intent before the write, and the answer after its check.
func execute(ctx context.Context, call provider.Call, runs record.Store, id string, work func() (any, error)) contract.Outcome {
	run, err := runs.Open(ctx, id)
	var bad *record.UnreadableError
	switch {
	case errors.Is(err, record.ErrBusy):
		return inspect(call, contract.Temporary, id, "busy")
	case errors.As(err, &bad):
		return inspect(call, contract.ResumeUnsafe, id, "unreadable")
	case err != nil:
		return inspect(call, contract.Runtime, id, "unsaved")
	}
	defer run.Close()
	saved, refused := decide(call, run.Record, id)
	if refused != nil {
		return *refused
	}
	if saved != nil {
		saved["run_id"] = id
		return answer(call, saved)
	}
	if run.Record != nil {
		err = run.Again(nclyVersion(), map[string]string{})
	} else {
		err = run.Create(record.Record{
			Path: call.Path, NclyVersion: nclyVersion(), Inputs: stated(call), Resolved: map[string]any{}, Tools: map[string]string{},
			Items: []record.Item{{Key: itemKey, Steps: []record.Step{{ID: stepID, Effect: record.EffectNonRepeatable}}}},
		})
	}
	if err == nil {
		err = run.Begin(0, 0)
	}
	if err != nil {
		return inspect(call, contract.Runtime, id, "unsaved")
	}
	res, err := work()
	var data fields
	if err == nil {
		data, err = created(res)
	}
	var raw []byte
	if err == nil {
		raw, err = json.Marshal(data)
	}
	if err != nil {
		// task started, so nothing proves that it added no task.
		out := failure(call, err)
		problem := contract.Problem{Code: contract.Runtime, Message: call.Printer.T("taskwarrior.run.unknown", fields{"ID": id})}
		if len(out.Errors) > 0 {
			problem = out.Errors[0]
		}
		_ = run.End(0, 0, record.StepUnknown, problem, record.Unknown)
		out.Data, out.Effect = map[string]string{"run_id": id}, run.Effect()
		return out
	}
	if err := run.Complete(0, 0, []record.Artifact{}, evidence{FormatVersion: 1, Answer: raw}); err != nil {
		out := inspect(call, contract.Runtime, id, "unsaved")
		out.Effect = run.Effect()
		return out
	}
	data["run_id"] = id
	out := answer(call, data)
	out.Effect = run.Effect()
	return out
}
