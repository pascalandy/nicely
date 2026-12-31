package eagle

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/record"
)

func processRun(ctx context.Context, call provider.Call, c client, run *record.Run, id, folderName, tag, model, prompt string, replace bool, count counts, initialResults []itemResult, initialSkipped map[string]bool) contract.Outcome {
	var err error
	var firstProblem *contract.Problem
	results := append([]itemResult{}, initialResults...)
	for i, saved := range run.Record.Items {
		if ctx.Err() != nil {
			return failed(&contract.Problem{Code: contract.Temporary, Message: "Eagle run timed out", Hint: "Resume with the same --run-id."}, id)
		}
		current, readProblem := c.item(ctx, saved.Key)
		if readProblem != nil {
			if firstProblem == nil {
				firstProblem = readProblem
			}
			results = append(results, itemResult{ID: saved.Key, Status: "failed"})
			continue
		}
		annotationStep := &run.Record.Items[i].Steps[1]
		if annotationStep.Status == record.StepUnknown {
			var pending evidence
			if json.Unmarshal(run.Record.Items[i].Steps[0].Evidence, &pending) != nil || pending.Text == "" {
				return unsafe(id, "saved inference evidence is unusable")
			}
			if current.Annotation == pending.Text && contains(current.Tags, tag) {
				if err = run.Complete(i, 1, []record.Artifact{}, map[string]any{"annotation": pending.Text, "tag": tag}); err != nil {
					return failed(&contract.Problem{Code: contract.Runtime, Message: "could not save verified annotation", Hint: "Resume with the same --run-id."}, id)
				}
				results = append(results, itemResult{ID: saved.Key, Status: "annotated", Annotation: pending.Text})
				continue
			}
			prob := &contract.Problem{Code: "EAGLE_RESUME_UNSAFE", Message: "an earlier annotation update cannot be verified", Hint: "Inspect the item before resuming this run."}
			_ = run.End(i, 1, record.StepUnknown, *prob, record.Unknown)
			return failed(prob, id)
		}
		if contains(current.Tags, tag) {
			if err = completeSavedItem(run, i); err != nil {
				return failed(&contract.Problem{Code: contract.Runtime, Message: "could not finalize the saved Eagle run", Hint: "Inspect the saved run."}, id)
			}
			if !initialSkipped[saved.Key] {
				results = append(results, itemResult{ID: saved.Key, Status: "skipped_tagged"})
			}
			continue
		}
		if strings.TrimSpace(current.Annotation) != "" && !replace {
			if err = completeSavedItem(run, i); err != nil {
				return failed(&contract.Problem{Code: contract.Runtime, Message: "could not finalize the saved Eagle run", Hint: "Inspect the saved run."}, id)
			}
			if !initialSkipped[saved.Key] {
				results = append(results, itemResult{ID: saved.Key, Status: "skipped_described"})
			}
			continue
		}
		step := &run.Record.Items[i].Steps[0]
		var ev evidence
		if step.Status == record.StepCompleted {
			if err = json.Unmarshal(step.Evidence, &ev); err != nil || ev.Text == "" {
				return unsafe(id, "saved inference evidence is unusable")
			}
		} else {
			if err = run.Begin(i, 0); err != nil {
				return failed(&contract.Problem{Code: contract.Runtime, Message: "could not record inference intent", Hint: "Resume with the same --run-id."}, id)
			}
			text, inferProblem := c.infer(ctx, current, model, prompt)
			if inferProblem != nil {
				_ = run.End(i, 0, record.StepFailed, *inferProblem, record.Failed)
				if firstProblem == nil {
					firstProblem = inferProblem
				}
				results = append(results, itemResult{ID: saved.Key, Status: "failed"})
				continue
			}
			sumModel := fingerprint(model)
			sumPrompt := fingerprint(prompt)
			ev = evidence{FormatVersion: 1, Text: text, ModelSHA256: sumModel, PromptSHA256: sumPrompt}
			if err = run.Complete(i, 0, []record.Artifact{}, ev); err != nil {
				return failed(&contract.Problem{Code: contract.Runtime, Message: "could not save inference evidence", Hint: "Resume with the same --run-id."}, id)
			}
		}
		latest, readProblem := c.item(ctx, saved.Key)
		if readProblem != nil {
			return failed(readProblem, id)
		}
		if contains(latest.Tags, tag) || (strings.TrimSpace(latest.Annotation) != "" && !replace) {
			results = append(results, itemResult{ID: saved.Key, Status: "skipped_changed"})
			continue
		}
		tags := append(append([]string{}, latest.Tags...), tag)
		if err = run.Begin(i, 1); err != nil {
			return failed(&contract.Problem{Code: contract.Runtime, Message: "could not record annotation intent", Hint: "Resume with the same --run-id."}, id)
		}
		writeErr := c.update(ctx, saved.Key, ev.Text, tags)
		if writeErr != nil {
			verify, verifyErr := c.item(ctx, saved.Key)
			if verifyErr != nil || verify.Annotation != ev.Text || !contains(verify.Tags, tag) {
				prob := &contract.Problem{Code: "EAGLE_RESUME_UNSAFE", Message: "annotation update result is unknown", Hint: "Inspect the item before resuming this run."}
				_ = run.End(i, 1, record.StepUnknown, *prob, record.Unknown)
				return failed(prob, id)
			}
		}
		verified, verifyErr := c.item(ctx, saved.Key)
		if verifyErr != nil || verified.Annotation != ev.Text || !contains(verified.Tags, tag) {
			prob := &contract.Problem{Code: "EAGLE_RESUME_UNSAFE", Message: "Eagle did not confirm the exact annotation and tag", Hint: "Inspect the item before resuming this run."}
			_ = run.End(i, 1, record.StepUnknown, *prob, record.Unknown)
			return failed(prob, id)
		}
		if err = run.Complete(i, 1, []record.Artifact{}, map[string]any{"annotation": ev.Text, "tag": tag}); err != nil {
			return failed(&contract.Problem{Code: contract.Runtime, Message: "could not save verified annotation", Hint: "Resume with the same --run-id."}, id)
		}
		results = append(results, itemResult{ID: saved.Key, Status: "annotated", Annotation: ev.Text})
	}
	o := contract.Outcome{Data: answer{RunID: id, Folder: folderName, IncludeDescendants: call.Flags["include-descendants"] == "true", Replace: replace, Counts: count, Items: results}}
	if firstProblem != nil {
		o.Errors = []contract.Problem{*firstProblem}
		o.Effect = run.Effect()
	}
	return o
}
