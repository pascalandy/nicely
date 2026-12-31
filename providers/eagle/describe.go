package eagle

import (
	"context"
	"fmt"
	"io"
	"os"
	"strings"
	"unicode/utf8"

	"github.com/pascalandy/nicely/providers/eagle/batch"
	"github.com/pascalandy/nicely/providers/eagle/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

const maxPromptFileBytes = 64 << 10

type describeDryRunAnswer struct {
	DryRun          bool                     `json:"dry_run"`
	Folder          batch.ResolvedFolderInfo `json:"folder"`
	Tag             string                   `json:"tag"`
	Model           string                   `json:"model"`
	Reasoning       string                   `json:"reasoning"`
	ReplaceExisting bool                     `json:"replace_existing"`
	Counts          batch.DryCounts          `json:"counts"`
	PendingChecks   []provider.PendingCheck  `json:"pending_checks"`
}

func readPromptFile(call provider.Call, path string) (string, *contract.Problem) {
	bad := func(detail string) *contract.Problem {
		return &contract.Problem{
			Code:    codePromptInvalid,
			Message: call.Printer.T("eagle.error.prompt_invalid", fields{"Path": provider.DisplayPath(path), "Detail": detail}),
			Hint:    call.Printer.T("eagle.hint.prompt_invalid", nil),
		}
	}
	info, err := os.Lstat(path)
	if err != nil {
		return "", bad(err.Error())
	}
	if !info.Mode().IsRegular() {
		return "", bad("path must be a regular file")
	}
	if info.Size() == 0 {
		return "", bad("file is empty")
	}
	if info.Size() > maxPromptFileBytes {
		return "", bad(fmt.Sprintf("file exceeds %d bytes", maxPromptFileBytes))
	}
	f, err := os.Open(path)
	if err != nil {
		return "", bad(err.Error())
	}
	defer func() { _ = f.Close() }()
	raw, err := io.ReadAll(io.LimitReader(f, maxPromptFileBytes+1))
	if err != nil {
		return "", bad(err.Error())
	}
	if len(raw) > maxPromptFileBytes {
		return "", bad(fmt.Sprintf("file exceeds %d bytes", maxPromptFileBytes))
	}
	if !utf8.Valid(raw) {
		return "", bad("file is not valid UTF-8")
	}
	text := strings.TrimSpace(string(raw))
	if text == "" {
		return "", bad("file contains only whitespace")
	}
	return text, nil
}

func handleDescribe(ctx context.Context, call provider.Call) contract.Outcome {
	cfg, prob := loadSettings(call)
	if prob != nil {
		return contract.Outcome{Errors: []contract.Problem{*prob}}
	}
	eagleURL, prob := resolveURLFlag(call, "eagle-url", cfg.eagleURL)
	if prob != nil {
		return contract.Outcome{Errors: []contract.Problem{*prob}}
	}
	lmURL, prob := resolveURLFlag(call, "lm-url", cfg.lmURL)
	if prob != nil {
		return contract.Outcome{Errors: []contract.Problem{*prob}}
	}
	folderQuery := strings.TrimSpace(call.Flags["folder"])
	tag := strings.TrimSpace(call.Flags["tag"])
	model := strings.TrimSpace(call.Flags["model"])
	if folderQuery == "" || tag == "" || model == "" {
		return provider.Fail(call, contract.UsageInvalid, "eagle.error.usage", "eagle.hint.usage", fields{"Detail": "--folder, --tag, and --model must be non-empty"})
	}
	prompt := strings.TrimSpace(call.Flags["prompt"])
	if pf, given := call.Flags["prompt-file"]; given {
		if prompt != "" {
			return provider.Fail(call, contract.UsageInvalid, "eagle.error.usage", "eagle.hint.usage", fields{"Detail": "use either --prompt or --prompt-file, not both"})
		}
		loaded, prob := readPromptFile(call, pf)
		if prob != nil {
			return contract.Outcome{Errors: []contract.Problem{*prob}}
		}
		prompt = loaded
	}
	reasoning := call.Flags["reasoning"]
	if reasoning == "" {
		reasoning = "off"
	}
	imageSource := call.Flags["image-source"]
	if imageSource == "" {
		imageSource = "auto"
	}
	maxTokens, _, prob := parseIntFlag(call, "max-tokens", 512, 32, 16384)
	if prob != nil {
		return contract.Outcome{Errors: []contract.Problem{*prob}}
	}
	temperature, prob := parseFloatFlag(call, "temperature", 0.2, 0, 1)
	if prob != nil {
		return contract.Outcome{Errors: []contract.Problem{*prob}}
	}
	maxImageDim, _, prob := parseIntFlag(call, "max-image-dim", 1024, 256, 4096)
	if prob != nil {
		return contract.Outcome{Errors: []contract.Problem{*prob}}
	}
	retries, _, prob := parseIntFlag(call, "retries", 2, 0, 5)
	if prob != nil {
		return contract.Outcome{Errors: []contract.Problem{*prob}}
	}
	limitItems, _, prob := parseIntFlag(call, "limit", 0, 1, 100000)
	if prob != nil {
		return contract.Outcome{Errors: []contract.Problem{*prob}}
	}
	maxConsec, _, prob := parseIntFlag(call, "max-consecutive-failures", 5, 1, 100)
	if prob != nil {
		return contract.Outcome{Errors: []contract.Problem{*prob}}
	}
	reqTimeout, _, prob := parseDurationFlag(call, "request-timeout", "120s")
	if prob != nil {
		return contract.Outcome{Errors: []contract.Problem{*prob}}
	}
	overallTimeout, hasOverall, prob := parseDurationFlag(call, "timeout", "")
	if prob != nil {
		return contract.Outcome{Errors: []contract.Problem{*prob}}
	}
	if hasOverall {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, overallTimeout)
		defer cancel()
	}

	batchCfg := batch.Config{
		Folder:                 folderQuery,
		Tag:                    tag,
		Model:                  model,
		IncludeSubfolders:      call.Flags["include-subfolders"] == "true",
		ReplaceExisting:        call.Flags["replace-existing"] == "true",
		SystemPrompt:           prompt,
		Reasoning:              reasoning,
		MaxTokens:              maxTokens,
		Temperature:            temperature,
		MaxImageDim:            maxImageDim,
		ImageSource:            imageSource,
		RequestTimeout:         reqTimeout,
		Retries:                retries,
		Limit:                  limitItems,
		MaxConsecutiveFailures: maxConsec,
	}

	eagleClient, lmClient := newClients(eagleURL, lmURL)
	plan, err := batch.Plan(ctx, eagleClient, lmClient, batchCfg)
	if err != nil {
		return mapError(call, err)
	}

	if call.Flags["dry-run"] == "true" {
		ans := describeDryRunAnswer{
			DryRun:          true,
			Folder:          plan.Folder,
			Tag:             tag,
			Model:           model,
			Reasoning:       reasoning,
			ReplaceExisting: batchCfg.ReplaceExisting,
			Counts:          plan.Counts,
			PendingChecks: []provider.PendingCheck{
				{ID: "lmstudio.inference", Message: call.Printer.T("eagle.pending.lm_inference", nil)},
				{ID: "eagle.write", Message: call.Printer.T("eagle.pending.eagle_write", nil)},
			},
		}
		if !call.JSON {
			provider.PrintLine(call, call.Printer.T("eagle.text.describe_dry_run", fields{
				"Path":             plan.Folder.Path,
				"ID":               plan.Folder.ID,
				"Folders":          plan.Folder.FolderCount,
				"Total":            plan.Counts.Total,
				"Planned":          plan.Counts.Planned,
				"ToDescribe":       plan.Counts.ToDescribe,
				"ToReplace":        plan.Counts.ToReplace,
				"AlreadyTagged":    plan.Counts.AlreadyTagged,
				"AlreadyDescribed": plan.Counts.AlreadyDescribed,
				"Unsupported":      plan.Counts.Unsupported,
				"Deleted":          plan.Counts.Deleted,
				"SkippedLimit":     plan.Counts.SkippedLimit,
			}))
		}
		return contract.Outcome{Data: ans}
	}

	var onProgress func(done, total int, item client.EagleItem, status string)
	if !call.JSON && call.Stderr != nil {
		onProgress = func(done, total int, item client.EagleItem, status string) {
			_, _ = fmt.Fprintln(call.Stderr, batch.FormatProgress(done, total, item, status))
		}
	}
	res := batch.Execute(ctx, eagleClient, lmClient, plan, batchCfg, onProgress)
	if !call.JSON {
		provider.PrintLine(call, call.Printer.T("eagle.text.describe_done", fields{
			"Path":             res.Folder.Path,
			"ID":               res.Folder.ID,
			"Described":        res.Counts.Described,
			"Replaced":         res.Counts.Replaced,
			"AlreadyTagged":    res.Counts.AlreadyTagged,
			"AlreadyDescribed": res.Counts.AlreadyDescribed,
			"ConcurrentEdit":   res.Counts.ConcurrentEdit,
			"Failed":           res.Counts.Failed,
			"Remaining":        res.Counts.Remaining,
		}))
	}
	if res.Interrupted {
		return contract.Outcome{Data: res}
	}
	if res.Counts.Failed > 0 || res.StoppedEarly {
		return contract.Outcome{
			Data: res,
			Errors: []contract.Problem{{
				Code:    codePartialFailure,
				Message: call.Printer.T("eagle.error.partial_failure", fields{"Failed": res.Counts.Failed}),
				Hint:    call.Printer.T("eagle.hint.partial_failure", nil),
			}},
		}
	}
	return contract.Outcome{Data: res}
}
