package batch

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/pascalandy/nicely/providers/eagle/client"
)

// DefaultPrompt is the built-in factual description instruction.
const DefaultPrompt = "Describe this image in 2 or 3 factual sentences. Lead with the main subject, then state the action, setting, distinctive visual details, and any important visible text quoted verbatim. Avoid filler about mood and never guess names or locations. Output only the description."

// DefaultUserMessage accompanies each image payload.
const DefaultUserMessage = "Describe this image following the system instructions."

// Disposition names the classification of one scanned Eagle item.
type Disposition string

const (
	DispositionDescribe         Disposition = "describe"
	DispositionReplace          Disposition = "replace"
	DispositionAlreadyTagged    Disposition = "already_tagged"
	DispositionAlreadyDescribed Disposition = "already_described"
	DispositionDeleted          Disposition = "deleted"
	DispositionUnsupported      Disposition = "unsupported"
)

// Config holds the validated runtime settings for one describe batch.
type Config struct {
	Folder                 string
	Tag                    string
	Model                  string
	IncludeSubfolders      bool
	ReplaceExisting        bool
	SystemPrompt           string
	Reasoning              string
	ReasoningExplicit      bool
	MaxTokens              int
	Temperature            float64
	MaxImageDim            int
	ImageSource            string
	RequestTimeout         time.Duration
	Retries                int
	RetryBackoff           time.Duration
	Limit                  int
	MaxConsecutiveFailures int
	// RecoveryWait is the first pause after a service failure. It doubles each time.
	RecoveryWait time.Duration
	// ItemAttempts is how many times one run tries an item that keeps failing.
	ItemAttempts int
}

// ResolvedFolderInfo summarizes the selected Eagle folder scope.
type ResolvedFolderInfo struct {
	ID                string `json:"id"`
	Name              string `json:"name"`
	Path              string `json:"path"`
	IncludeSubfolders bool   `json:"include_subfolders"`
	FolderCount       int    `json:"folder_count"`
}

// DryCounts holds the pre-execution classification counts.
type DryCounts struct {
	Total            int `json:"total"`
	ToDescribe       int `json:"to_describe"`
	ToReplace        int `json:"to_replace"`
	Planned          int `json:"planned"`
	AlreadyTagged    int `json:"already_tagged"`
	AlreadyDescribed int `json:"already_described"`
	Unsupported      int `json:"unsupported"`
	Deleted          int `json:"deleted"`
	SkippedLimit     int `json:"skipped_limit"`
}

// RunCounts holds the final execution counts.
type RunCounts struct {
	Total            int `json:"total"`
	Described        int `json:"described"`
	Replaced         int `json:"replaced"`
	AlreadyTagged    int `json:"already_tagged"`
	AlreadyDescribed int `json:"already_described"`
	ConcurrentEdit   int `json:"concurrent_edit"`
	Unsupported      int `json:"unsupported"`
	Deleted          int `json:"deleted"`
	Failed           int `json:"failed"`
	SkippedLimit     int `json:"skipped_limit"`
	Remaining        int `json:"remaining"`
}

// Candidate pairs one scanned Eagle item with its planned action.
type Candidate struct {
	Item        client.EagleItem
	Disposition Disposition
}

// PlanResult holds the resolved scope and item plan shared by dry-run and execution.
type PlanResult struct {
	LibraryPath string
	Reasoning   string
	Folder      ResolvedFolderInfo
	Counts      DryCounts
	Candidates  []Candidate
}

// PlannedReplacements returns how many candidates kept after --limit will overwrite existing text.
func (p *PlanResult) PlannedReplacements() int {
	n := 0
	for _, c := range p.Candidates {
		if c.Disposition == DispositionReplace {
			n++
		}
	}
	return n
}

// ItemFailure records one failed item without aborting the batch.
type ItemFailure struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Stage   string `json:"stage"`
	Message string `json:"message"`
}

// RunResult summarizes a completed, early-stopped, or interrupted describe run.
type RunResult struct {
	Folder          ResolvedFolderInfo `json:"folder"`
	Tag             string             `json:"tag"`
	Model           string             `json:"model"`
	Reasoning       string             `json:"reasoning"`
	ReplaceExisting bool               `json:"replace_existing"`
	Interrupted     bool               `json:"interrupted"`
	StoppedEarly    bool               `json:"stopped_early"`
	StopReason      string             `json:"stop_reason,omitempty"`
	StopDetail      string             `json:"stop_detail,omitempty"`
	Counts          RunCounts          `json:"counts"`
	Failures        []ItemFailure      `json:"failures"`
}

// EagleAPI defines the Eagle V2 operations used by Plan and Execute.
type EagleAPI interface {
	LibraryInfo(ctx context.Context) (client.LibraryInfo, error)
	ListFolders(ctx context.Context) ([]client.EagleFolder, error)
	ListFolderItems(ctx context.Context, folderID string) ([]client.EagleItem, error)
	GetItem(ctx context.Context, id string) (*client.EagleItem, error)
	UpdateItem(ctx context.Context, id, annotation string, tags []string) (client.EagleItem, error)
	ThumbnailPath(ctx context.Context, id string) (string, error)
}

// LMAPI defines the LM Studio V1 operations used by Plan and Execute.
type LMAPI interface {
	ValidateModel(ctx context.Context, modelKey, reasoning string, reasoningExplicit bool) (client.LMModel, string, error)
	DescribeImage(ctx context.Context, req client.ChatRequest) (client.ChatResult, error)
}

// ClassifyItem classifies one Eagle item into a deterministic disposition.
func ClassifyItem(item client.EagleItem, tag string, replaceExisting bool) Disposition {
	if item.IsDeleted {
		return DispositionDeleted
	}
	if slices.Contains(item.Tags, tag) {
		return DispositionAlreadyTagged
	}
	if !client.IsSupportedImageExt(item.Ext) {
		return DispositionUnsupported
	}
	if strings.TrimSpace(item.Annotation) != "" {
		if replaceExisting {
			return DispositionReplace
		}
		return DispositionAlreadyDescribed
	}
	return DispositionDescribe
}

// MergeTag appends tag to existing tags without duplicating or dropping any tag.
func MergeTag(existing []string, tag string) []string {
	out := make([]string, 0, len(existing)+1)
	seen := false
	for _, t := range existing {
		out = append(out, t)
		if t == tag {
			seen = true
		}
	}
	if !seen {
		out = append(out, tag)
	}
	return out
}

// Plan resolves the target folder, validates LM Studio, and classifies all items.
func Plan(ctx context.Context, eagle EagleAPI, lm LMAPI, cfg Config) (*PlanResult, error) {
	backoff := cfg.RetryBackoff
	if backoff <= 0 {
		backoff = 250 * time.Millisecond
	}
	lib, err := retryCall(ctx, cfg.Retries, backoff, isRetryableEagleErr, func() (client.LibraryInfo, error) {
		return eagle.LibraryInfo(ctx)
	})
	if err != nil {
		return nil, err
	}
	roots, err := retryCall(ctx, cfg.Retries, backoff, isRetryableEagleErr, func() ([]client.EagleFolder, error) {
		return eagle.ListFolders(ctx)
	})
	if err != nil {
		return nil, err
	}
	flat := FlattenFolders(roots)
	resolved, err := ResolveFolder(flat, cfg.Folder)
	if err != nil {
		return nil, err
	}
	effectiveReasoning, err := retryCall(ctx, cfg.Retries, backoff, isRetryableLMErr, func() (string, error) {
		_, eff, vErr := lm.ValidateModel(ctx, cfg.Model, cfg.Reasoning, cfg.ReasoningExplicit)
		return eff, vErr
	})
	if err != nil {
		return nil, err
	}
	targetIDs := TargetFolderIDs(resolved, cfg.IncludeSubfolders)
	seen := make(map[string]bool)
	var items []client.EagleItem
	for _, fid := range targetIDs {
		pageItems, err := retryCall(ctx, cfg.Retries, backoff, isRetryableEagleErr, func() ([]client.EagleItem, error) {
			return eagle.ListFolderItems(ctx, fid)
		})
		if err != nil {
			return nil, err
		}
		for _, item := range pageItems {
			if seen[item.ID] {
				continue
			}
			seen[item.ID] = true
			items = append(items, item)
		}
	}

	var counts DryCounts
	counts.Total = len(items)
	var candidates []Candidate
	for _, item := range items {
		disp := ClassifyItem(item, cfg.Tag, cfg.ReplaceExisting)
		switch disp {
		case DispositionDeleted:
			counts.Deleted++
		case DispositionAlreadyTagged:
			counts.AlreadyTagged++
		case DispositionUnsupported:
			counts.Unsupported++
		case DispositionAlreadyDescribed:
			counts.AlreadyDescribed++
		case DispositionDescribe:
			counts.ToDescribe++
			candidates = append(candidates, Candidate{Item: item, Disposition: disp})
		case DispositionReplace:
			counts.ToReplace++
			candidates = append(candidates, Candidate{Item: item, Disposition: disp})
		}
	}
	if cfg.Limit > 0 && len(candidates) > cfg.Limit {
		counts.SkippedLimit = len(candidates) - cfg.Limit
		candidates = candidates[:cfg.Limit]
	}
	counts.Planned = len(candidates)

	return &PlanResult{
		LibraryPath: lib.Path,
		Reasoning:   effectiveReasoning,
		Folder: ResolvedFolderInfo{
			ID:                resolved.ID,
			Name:              resolved.Name,
			Path:              resolved.Path,
			IncludeSubfolders: cfg.IncludeSubfolders,
			FolderCount:       len(targetIDs),
		},
		Counts:     counts,
		Candidates: candidates,
	}, nil
}
