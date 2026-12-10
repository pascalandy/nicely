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
	QueueFile string
	Verbose   *int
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

func (c *Client) RunQueue(ctx context.Context, req QueueRunReq) (QueueRunResult, error) {
	jobs, err := InspectQueue(req.QueueFile)
	if err != nil {
		return QueueRunResult{}, err
	}
	outputs := make([]string, 0, len(jobs))
	for _, job := range jobs {
		if err := ValidateInputSource(job.Input, "input"); err != nil {
			return QueueRunResult{}, err
		}
		if err := ValidateOutputFile(job.Output, "output"); err != nil {
			return QueueRunResult{}, err
		}
		if err := ValidateDistinctPaths(job.Input, job.Output, "output"); err != nil {
			return QueueRunResult{}, err
		}
		outputs = append(outputs, job.Output)
	}
	args := []string{"--queue-import-file", req.QueueFile}
	if req.Verbose != nil {
		if *req.Verbose < 0 || *req.Verbose > 2 {
			return QueueRunResult{}, &UsageError{
				Name: "handbrake-verbose", HintKey: "range",
				HintData: map[string]any{"Min": "0", "Max": "2"},
				Reason:   "handbrake-verbose must be between 0 and 2",
			}
		}
		args = append(args, fmt.Sprintf("--verbose=%d", *req.Verbose))
	}
	if _, err := c.invoke(ctx, req.QueueFile, modeQueue, discardStdout, args...); err != nil {
		return QueueRunResult{}, err
	}
	for _, out := range outputs {
		info, err := os.Stat(out)
		if err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
			return QueueRunResult{}, &EncodeFailedError{Reason: "queue job produced no output file"}
		}
	}
	return QueueRunResult{QueueFile: req.QueueFile, Outputs: outputs}, nil
}
