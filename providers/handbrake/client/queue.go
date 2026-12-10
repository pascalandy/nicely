package client

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
)

type QueueJobPaths struct {
	Input  string
	Output string
}

type QueueRunReq struct {
	QueueFile      string
	Verbose        *int
	AllowOverwrite bool
}

type QueueRunResult struct {
	QueueFile string   `json:"queue_file"`
	Outputs   []string `json:"outputs"`
}

type rawQueueEntry struct {
	Job struct {
		Source struct {
			Path string `json:"Path"`
		} `json:"Source"`
		Destination struct {
			File string `json:"File"`
		} `json:"Destination"`
	} `json:"Job"`
}

// InspectQueue reads a HandBrake queue file and validates each job's paths.
func InspectQueue(path string) ([]QueueJobPaths, error) {
	if err := ValidateRegularFile(path, "queue-file"); err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, &InvalidQueueError{Reason: "could not read queue file"}
	}
	var entries []rawQueueEntry
	if err := json.Unmarshal(data, &entries); err != nil || len(entries) == 0 {
		return nil, &InvalidQueueError{Reason: "queue file must be a non-empty JSON job array"}
	}
	jobs := make([]QueueJobPaths, 0, len(entries))
	for _, entry := range entries {
		in := entry.Job.Source.Path
		out := entry.Job.Destination.File
		if in == "" || out == "" {
			return nil, &InvalidQueueError{Reason: "queue job lacks Source.Path or Destination.File"}
		}
		jobs = append(jobs, QueueJobPaths{Input: in, Output: out})
	}
	return jobs, nil
}

// ValidateQueueJobs checks all queue inputs and outputs for cross-job conflicts.
func ValidateQueueJobs(jobs []QueueJobPaths) error {
	if len(jobs) == 0 {
		return &InvalidQueueError{Reason: "queue file must contain at least one job"}
	}
	seenOut := make(map[string]struct{}, len(jobs))
	outInfos := make([]os.FileInfo, 0, len(jobs))
	for _, job := range jobs {
		if err := ValidateInputSource(job.Input, "input"); err != nil {
			return err
		}
		if err := ValidateOutputFile(job.Output, "output"); err != nil {
			return err
		}
		canonOut := canonicalPath(job.Output)
		if _, dup := seenOut[canonOut]; dup {
			return &UsageError{Name: "queue-file", HintKey: "queue_conflict", Reason: "queue jobs share a destination path"}
		}
		if info, err := os.Stat(canonOut); err == nil {
			for _, prev := range outInfos {
				if os.SameFile(prev, info) {
					return &UsageError{Name: "queue-file", HintKey: "queue_conflict", Reason: "queue jobs share a destination file"}
				}
			}
			outInfos = append(outInfos, info)
		}
		seenOut[canonOut] = struct{}{}
	}
	for _, job := range jobs {
		for _, other := range jobs {
			if err := ValidateDistinctPaths(job.Input, other.Output, "queue-file"); err != nil {
				return &UsageError{Name: "queue-file", HintKey: "queue_conflict", Reason: "queue destination conflicts with a queue source"}
			}
		}
	}
	return nil
}

func (c *Client) RunQueue(ctx context.Context, req QueueRunReq) (QueueRunResult, error) {
	jobs, err := InspectQueue(req.QueueFile)
	if err != nil {
		return QueueRunResult{}, err
	}
	if err := ValidateQueueJobs(jobs); err != nil {
		return QueueRunResult{}, err
	}
	if req.Verbose != nil && (*req.Verbose < 0 || *req.Verbose > 2) {
		return QueueRunResult{}, &UsageError{
			Name: "handbrake-verbose", HintKey: "range",
			HintData: map[string]any{"Min": "0", "Max": "2"},
			Reason:   "handbrake-verbose must be between 0 and 2",
		}
	}
	staged := make([]*stagedOutput, 0, len(jobs))
	defer func() {
		for _, s := range staged {
			s.cleanup()
		}
	}()
	outputs := make([]string, 0, len(jobs))
	for _, job := range jobs {
		s, stageErr := stageOutput(job.Output)
		if stageErr != nil {
			return QueueRunResult{}, stageErr
		}
		staged = append(staged, s)
		outputs = append(outputs, job.Output)
	}
	stagedQueue, err := writeStagedQueue(req.QueueFile, staged)
	if err != nil {
		return QueueRunResult{}, err
	}
	defer func() { _ = os.Remove(stagedQueue) }()
	args := []string{"--queue-import-file", stagedQueue}
	if req.Verbose != nil {
		args = append(args, fmt.Sprintf("--verbose=%d", *req.Verbose))
	}
	raw, err := c.invoke(ctx, req.QueueFile, modeQueue, discardStdout, args...)
	if err != nil {
		return QueueRunResult{}, err
	}
	if countExactLine(textLines(raw.stderr), "Encode done!") < len(jobs) {
		return QueueRunResult{}, &EncodeFailedError{Reason: "handbrake did not finish every queue job"}
	}
	if err := publishAll(staged, req.AllowOverwrite); err != nil {
		return QueueRunResult{}, err
	}
	return QueueRunResult{QueueFile: req.QueueFile, Outputs: outputs}, nil
}

func writeStagedQueue(sourcePath string, staged []*stagedOutput) (string, error) {
	raw, err := os.ReadFile(sourcePath)
	if err != nil {
		return "", &InvalidQueueError{Reason: "could not read queue file"}
	}
	var entries []map[string]json.RawMessage
	if err := json.Unmarshal(raw, &entries); err != nil || len(entries) != len(staged) {
		return "", &InvalidQueueError{Reason: "queue file changed before staging"}
	}
	for i, entry := range entries {
		var job map[string]json.RawMessage
		if err := json.Unmarshal(entry["Job"], &job); err != nil {
			return "", &InvalidQueueError{Reason: "queue entry has invalid Job object"}
		}
		var dest map[string]json.RawMessage
		if err := json.Unmarshal(job["Destination"], &dest); err != nil {
			return "", &InvalidQueueError{Reason: "queue entry has invalid Destination object"}
		}
		destFile, err := json.Marshal(staged[i].path)
		if err != nil {
			return "", &RuntimeError{Reason: "could not encode staged queue destination"}
		}
		dest["File"] = destFile
		destRaw, err := json.Marshal(dest)
		if err != nil {
			return "", &RuntimeError{Reason: "could not encode staged destination object"}
		}
		job["Destination"] = destRaw
		jobRaw, err := json.Marshal(job)
		if err != nil {
			return "", &RuntimeError{Reason: "could not encode staged job object"}
		}
		entry["Job"] = jobRaw
	}
	rewritten, err := json.Marshal(entries)
	if err != nil {
		return "", &RuntimeError{Reason: "could not encode staged queue file"}
	}
	tmp, err := os.CreateTemp("", ".ncly-handbrake-queue-*.json")
	if err != nil {
		return "", &RuntimeError{Reason: "could not create staged queue file"}
	}
	name := tmp.Name()
	if _, err := tmp.Write(rewritten); err != nil {
		_ = tmp.Close()
		_ = os.Remove(name)
		return "", &RuntimeError{Reason: "could not write staged queue file"}
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(name)
		return "", &RuntimeError{Reason: "could not close staged queue file"}
	}
	return name, nil
}
