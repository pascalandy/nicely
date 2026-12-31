// Package eagle describes selected Eagle assets with a local LM Studio model.
package eagle

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/pascalandy/nicely/sdk/command"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/record"
)

//go:embed manifest.toml
var manifest []byte

//go:embed locales/*.toml
var locales embed.FS

//go:embed skill
var skill embed.FS

// Provider runs `ncly eagle describe`.
var Provider = provider.Provider{Manifest: manifest, Locales: locales, Skill: skill, Handlers: map[string]provider.Handler{"eagle describe": describe}}

func describe(ctx context.Context, call provider.Call) contract.Outcome {
	p := call.Printer
	folderName, tag := strings.TrimSpace(call.Flags["folder"]), strings.TrimSpace(call.Flags["tag"])
	if folderName == "" || tag == "" {
		return failed(&contract.Problem{Code: contract.UsageInvalid, Message: "folder and tag are required", Hint: "Give --folder and --tag."}, "")
	}
	timeout := call.Flags["timeout"]
	if timeout == "" {
		timeout = "24h"
	}
	limit, ok := command.Duration(timeout)
	if !ok {
		return failed(&contract.Problem{Code: contract.UsageInvalid, Message: "invalid timeout", Hint: "Give a duration above zero, such as 30s."}, "")
	}
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	id := call.Flags["run-id"]
	if id != "" && !record.ValidID(id) {
		return failed(&contract.Problem{Code: contract.UsageInvalid, Message: "invalid run ID", Hint: "Use 1 to 64 lowercase letters, digits, and hyphens."}, "")
	}
	eagleURL := strings.TrimRight(call.Flags["eagle-url"], "/")
	if eagleURL == "" {
		eagleURL = "http://localhost:41595/api/v2"
	}
	lmURL := strings.TrimRight(call.Flags["lmstudio-url"], "/")
	if lmURL == "" {
		lmURL = "http://localhost:1234/v1"
	}
	model := call.Flags["model"]
	if model == "" {
		model = "qwen/qwen4-35b-a3b"
	}
	promptFile := strings.TrimSpace(call.Flags["prompt-file"])
	prompt := strings.TrimSpace(call.Flags["prompt"])
	if promptFile != "" && prompt != "" {
		return failed(&contract.Problem{Code: contract.UsageInvalid, Message: "prompt and prompt-file cannot both be set", Hint: "Give one prompt source."}, id)
	}
	if promptFile != "" {
		data, err := os.ReadFile(promptFile)
		if err != nil {
			return failed(&contract.Problem{Code: contract.UsageInvalid, Message: "cannot read prompt-file", Hint: "Give a readable regular file."}, id)
		}
		prompt = strings.TrimSpace(string(data))
		if prompt == "" {
			return failed(&contract.Problem{Code: contract.UsageInvalid, Message: "prompt-file is empty", Hint: "Give a prompt file with text."}, id)
		}
	}
	if prompt == "" {
		prompt = defaultPrompt
	}
	replace := call.Flags["replace"] == "true"
	c := client{http: &http.Client{}, eagle: eagleURL, lm: lmURL}
	folders, problem := c.folders(ctx)
	if problem != nil {
		return failed(problem, id)
	}
	matches := []folder{}
	for _, f := range folders {
		if f.Name == folderName {
			matches = append(matches, f)
		}
	}
	if len(matches) != 1 {
		return failed(&contract.Problem{Code: "EAGLE_FOLDER_AMBIGUOUS", Message: fmt.Sprintf("folder name matched %d folders", len(matches)), Hint: "Choose a folder name that matches exactly one Eagle folder."}, id)
	}
	selected := map[string]bool{matches[0].ID: true}
	if call.Flags["include-descendants"] == "true" {
		for changed := true; changed; {
			changed = false
			for _, f := range folders {
				if selected[f.ParentID] && !selected[f.ID] {
					selected[f.ID] = true
					changed = true
				}
			}
		}
	}
	items, problem := c.items(ctx, selected)
	if problem != nil {
		return failed(problem, id)
	}
	// Print the complete plan before any mutating request. This result is also stable under --json.
	count := counts{Total: len(items)}
	candidates := []item{}
	initialResults := []itemResult{}
	initialSkipped := map[string]bool{}
	for _, it := range items {
		if contains(it.Tags, tag) {
			count.TaggedToSkip++
			initialResults = append(initialResults, itemResult{ID: it.ID, Status: "skipped_tagged"})
			initialSkipped[it.ID] = true
		} else if strings.TrimSpace(it.Annotation) != "" {
			count.DescribedWithoutTag++
			if replace {
				count.ToProcess++
				candidates = append(candidates, it)
			} else {
				initialResults = append(initialResults, itemResult{ID: it.ID, Status: "skipped_described"})
				initialSkipped[it.ID] = true
			}
		} else {
			count.ToProcess++
			candidates = append(candidates, it)
		}
	}
	if call.Flags["dry-run"] == "true" {
		plan := make([]planItem, 0, len(candidates))
		for _, it := range candidates {
			plan = append(plan, planItem{Key: it.ID, Steps: []string{"infer", "annotate"}})
		}
		return contract.Outcome{Data: answer{DryRun: true, Folder: folderName, IncludeDescendants: call.Flags["include-descendants"] == "true", Replace: replace, Counts: count, Plan: plan, Pending: []check{{ID: "lmstudio", Message: "Inference and item updates run only during execution."}}}}
	}
	if call.Stderr != nil {
		_, _ = fmt.Fprintf(call.Stderr, "folder=%s folder_id=%s include_descendants=%t replace=%t total=%d tagged_to_skip=%d already_described_without_tag=%d to_process=%d\n", folderName, matches[0].ID, call.Flags["include-descendants"] == "true", replace, count.Total, count.TaggedToSkip, count.DescribedWithoutTag, count.ToProcess)
	}
	if len(candidates) == 0 && id == "" {
		return contract.Outcome{Data: answer{RunID: id, Folder: folderName, IncludeDescendants: call.Flags["include-descendants"] == "true", Replace: replace, Counts: count, Items: initialResults}}
	}
	store, problem := record.Runs(p)
	if problem != nil {
		return failed(problem, id)
	}
	if id == "" {
		id = record.NewID(time.Now())
	}
	run, err := store.Open(ctx, id)
	if err != nil {
		var unreadable *record.UnreadableError
		switch {
		case errors.Is(err, record.ErrBusy):
			return failed(&contract.Problem{Code: contract.Temporary, Message: "another Eagle run is active", Hint: "Retry after the active run ends."}, id)
		case errors.As(err, &unreadable):
			return unsafe(id, "the saved Eagle run is unreadable")
		default:
			return failed(&contract.Problem{Code: contract.Runtime, Message: "could not open Eagle run", Hint: "Inspect the Nicely state folder."}, id)
		}
	}
	if len(candidates) == 0 {
		return contract.Outcome{Data: answer{RunID: id, Folder: folderName, IncludeDescendants: call.Flags["include-descendants"] == "true", Replace: replace, Counts: count, Items: initialResults}}
	}
	defer run.Close()
	if run.Record == nil {
		recItems := make([]record.Item, 0, len(candidates))
		for _, it := range candidates {
			recItems = append(recItems, record.Item{Key: it.ID, Steps: []record.Step{{ID: "infer", Effect: record.EffectRepeatable}, {ID: "annotate", Effect: record.EffectRepeatable}}})
		}
		if err = run.Create(record.Record{Path: call.Path, NclyVersion: version(), Inputs: map[string]any{"folder": folderName, "tag": tag, "include_descendants": call.Flags["include-descendants"] == "true", "replace": replace}, Resolved: map[string]any{"folder_id": matches[0].ID, "model": model, "prompt_sha256": fingerprint(prompt)}, Tools: map[string]string{}, Items: recItems}); err != nil {
			return failed(&contract.Problem{Code: contract.Runtime, Message: "could not save Eagle run", Hint: "Check the Nicely state folder."}, id)
		}
	} else {
		if run.Record.Path != call.Path || run.Record.Inputs["folder"] != folderName || run.Record.Inputs["tag"] != tag || run.Record.Inputs["replace"] != replace || run.Record.Inputs["include_descendants"] != (call.Flags["include-descendants"] == "true") || run.Record.Resolved["model"] != model || run.Record.Resolved["prompt_sha256"] != fingerprint(prompt) {
			return failed(&contract.Problem{Code: contract.UsageInvalid, Message: "run ID belongs to another selection", Hint: "Use the original folder, tag, prompt, model, and flags, or choose another run ID."}, id)
		}
		if run.Record.Status == record.Completed {
			return contract.Outcome{Data: answer{RunID: id, Folder: folderName, IncludeDescendants: call.Flags["include-descendants"] == "true", Replace: replace, Counts: count, Items: initialResults}}
		}
		if err = run.Again(version(), map[string]string{}); err != nil {
			return failed(&contract.Problem{Code: contract.Runtime, Message: "could not resume Eagle run", Hint: "Inspect the saved run."}, id)
		}
	}
	return processRun(ctx, call, c, run, id, folderName, tag, model, prompt, replace, count, initialResults, initialSkipped)
}
