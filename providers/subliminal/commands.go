package subliminal

import (
	"context"
	"strings"

	"github.com/pascalandy/nicely/providers/subliminal/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/tui"
)

func handleCacheClear(ctx context.Context, call provider.Call) contract.Outcome {
	r := newRequest(call)
	if r.err != nil {
		return r.failure(r.err)
	}
	req := client.CacheClearRequest{
		CacheDir: r.flag("cache-dir"),
		Config:   r.flag("config"),
	}
	plan, err := client.PrepareCacheClear(req)
	if err != nil {
		return r.failure(err)
	}
	c := client.New(call, manifest)
	if err := c.CheckProgram(ctx, "subliminal"); err != nil {
		return r.failure(err)
	}
	needsConfirm := len(plan.ExistingFiles) > 0 && !r.is("force")
	if r.is("dry-run") {
		return r.cacheDryRun(plan, needsConfirm)
	}
	if needsConfirm {
		facts := []tui.Fact{
			{Label: call.Printer.T("subliminal.confirm.cache_dir"), Value: display(plan.CacheDir)},
			{Label: call.Printer.T("subliminal.confirm.files"), Value: call.Printer.Number(float64(len(plan.ExistingFiles)), 0)},
		}
		if code, key := r.confirm(ctx, "subliminal.confirm.cache_clear", facts); code != "" {
			return r.fail(code, key, "subliminal.confirm.hint", nil)
		}
	}
	res, err := c.ClearCache(ctx, req)
	if err != nil {
		return r.failure(err)
	}
	if res.Cleared {
		r.print(call.Printer.N("subliminal.text.cache_cleared", res.RemovedCount, fields{"Dir": display(res.CacheDir)}))
	} else {
		r.print(call.Printer.T("subliminal.text.cache_already_clean", fields{"Dir": display(res.CacheDir)}))
	}
	return contract.Outcome{
		Data: fields{
			"cache_dir":     res.CacheDir,
			"cleared":       res.Cleared,
			"removed_files": res.RemovedFiles,
			"removed_count": res.RemovedCount,
		},
		Warnings: r.configWarnings(res.ConfigWarnings),
		Effect:   contract.NonRepeatableEffect,
	}
}

func (r *request) cacheDryRun(plan client.CachePlan, needsConfirm bool) contract.Outcome {
	p := r.call.Printer
	pending := []pendingCheck{}
	if len(plan.ExistingFiles) > 0 {
		pending = append(pending, pendingCheck{ID: "subliminal.cache_clear", Message: p.T("subliminal.pending.cache_clear")})
	}
	if needsConfirm {
		pending = append(pending, pendingCheck{ID: "subliminal.confirm", Message: p.T("subliminal.pending.confirm")})
	}
	existing := plan.ExistingFiles
	if existing == nil {
		existing = []string{}
	}
	r.print(p.N("subliminal.text.cache_dry_run", len(existing), fields{"Dir": display(plan.CacheDir)}))
	for _, check := range pending {
		r.print(check.Message)
	}
	return contract.Outcome{Data: fields{
		"dry_run":               true,
		"cache_dir":             plan.CacheDir,
		"existing_files":        existing,
		"confirmation_required": needsConfirm,
		"pending_checks":        pending,
	}}
}

func handleDownload(ctx context.Context, call provider.Call) contract.Outcome {
	r := newRequest(call)
	req := r.downloadRequest()
	if r.err != nil {
		return r.failure(r.err)
	}
	plan, err := client.PrepareDownload(req)
	if err != nil {
		return r.failure(err)
	}
	c := client.New(call, manifest)
	if err := c.CheckProgram(ctx, "subliminal"); err != nil {
		return r.failure(err)
	}
	if plan.ConditionalBinary != "" {
		if err := c.CheckProgram(ctx, plan.ConditionalBinary); err != nil {
			return r.failure(err)
		}
	}
	needsConfirm := len(plan.Conflicts) > 0 && !r.is("force")
	if r.is("dry-run") {
		if err := c.PreflightDownload(ctx, req, plan); err != nil {
			return r.failure(err)
		}
		return r.downloadDryRun(req, plan, needsConfirm)
	}
	if needsConfirm {
		facts := []tui.Fact{
			{Label: call.Printer.T("subliminal.confirm.files"), Value: call.Printer.Number(float64(len(plan.Conflicts)), 0)},
		}
		if code, key := r.confirm(ctx, "subliminal.confirm.overwrite", facts); code != "" {
			return r.fail(code, key, "subliminal.confirm.hint", nil)
		}
	}
	res, err := c.Download(ctx, req)
	if err != nil {
		return r.failure(err)
	}
	return r.downloadOutcome(res)
}

func (r *request) downloadDryRun(req client.DownloadRequest, plan client.DownloadPlan, needsConfirm bool) contract.Outcome {
	p := r.call.Printer
	pending := []pendingCheck{{ID: "subliminal.execute", Message: p.T("subliminal.pending.execute")}}
	if needsConfirm {
		pending = append(pending, pendingCheck{ID: "subliminal.confirm", Message: p.T("subliminal.pending.confirm")})
	}
	conflicts := plan.Conflicts
	if conflicts == nil {
		conflicts = []string{}
	}
	data := fields{
		"dry_run":               true,
		"paths":                 req.Paths,
		"languages":             req.Languages,
		"conflicts":             conflicts,
		"confirmation_required": needsConfirm,
		"pending_checks":        pending,
	}
	if plan.OutputDir != "" {
		data["directory"] = plan.OutputDir
	}
	if plan.CacheDir != "" {
		data["cache_dir"] = plan.CacheDir
	}
	r.print(p.N("subliminal.text.download_dry_run", len(req.Paths)))
	for _, check := range pending {
		r.print(check.Message)
	}
	return contract.Outcome{Data: data}
}

func (r *request) downloadOutcome(res client.DownloadResult) contract.Outcome {
	p := r.call.Printer
	items := make([]contract.Item, len(res.Items))
	anyFailed := false
	for i, it := range res.Items {
		itemData := fields{
			"path":        it.Path,
			"kind":        it.Kind,
			"downloaded":  it.Downloaded,
			"ignored":     it.Ignored,
			"saved_files": it.SavedFiles,
			"subtitles":   it.Subtitles,
		}
		if it.Error != nil {
			anyFailed = true
			items[i] = contract.Item{
				Data:   itemData,
				Errors: []contract.Problem{r.problem(client.CodeVideoError, "subliminal.error.video_error", "subliminal.hint.video_error", fields{"Path": display(it.Path)})},
			}
			continue
		}
		items[i] = contract.Item{Data: itemData}
		for _, saved := range it.SavedFiles {
			r.print(p.T("subliminal.text.download_saved", fields{"Path": display(saved)}))
		}
	}
	failedProviders := res.FailedProviders
	if failedProviders == nil {
		failedProviders = []string{}
	}
	discardedProviders := res.DiscardedProviders
	if discardedProviders == nil {
		discardedProviders = []string{}
	}
	warnings := r.configWarnings(res.ConfigWarnings)
	if len(failedProviders) > 0 {
		warnings = append(warnings, r.problem(
			client.WarnProviderWarning,
			"subliminal.warning.provider",
			"subliminal.warning.provider_hint",
			fields{"Providers": strings.Join(failedProviders, ", ")},
		))
	}
	r.print(p.N("subliminal.text.download_summary", res.TotalDownloaded, fields{
		"Collected": p.Number(float64(res.TotalCollected), 0),
		"Ignored":   p.Number(float64(res.TotalIgnored), 0),
		"Errors":    p.Number(float64(res.TotalErrors), 0),
	}))
	outcome := contract.Outcome{
		Data: fields{
			"collected":           res.TotalCollected,
			"ignored":             res.TotalIgnored,
			"downloaded":          res.TotalDownloaded,
			"error_count":         res.TotalErrors,
			"no_providers":        res.NoProviders,
			"failed_providers":    failedProviders,
			"discarded_providers": discardedProviders,
		},
		Results:  items,
		Warnings: warnings,
		Effect:   contract.NonRepeatableEffect,
	}
	if anyFailed {
		outcome.Errors = []contract.Problem{r.problem(contract.Runtime, "subliminal.error.batch_failed", "subliminal.hint.batch_failed", nil)}
	}
	return outcome
}
