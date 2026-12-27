package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/tools/cmd/distill/records"
)

func commandJobs(dir string, commands map[string]bool) error {
	data, err := os.ReadFile(filepath.Join(dir, "progress.toml"))
	if err != nil {
		return err
	}
	progress, ds := records.DecodeProgress("progress.toml", data)
	if len(ds) > 0 {
		return fmt.Errorf("progress: %v", ds)
	}
	return checkCommandJobs(progress.Jobs, commands)
}

func checkCommandJobs(jobs []records.Job, commands map[string]bool) error {
	for _, job := range jobs {
		if job.Class != "command" {
			continue
		}
		switch job.Status {
		case "blocked":
			if strings.TrimSpace(job.Command) == "" {
				return fmt.Errorf("%s: name the planned command", job.ID)
			}
		case "implemented", "tested":
			if !commands[job.Command] {
				return fmt.Errorf("%s: %q is not an executable manifest command", job.ID, job.Command)
			}
		}
	}
	return nil
}

func TestCommandJobTargets(t *testing.T) {
	if err := checkCommandJobs([]records.Job{{Class: "internal", Status: "tested"}}, nil); err != nil {
		t.Errorf("internal job needs no command: %v", err)
	}
	commands := map[string]bool{"demo features": false, "demo features list": true}
	for _, tc := range []struct {
		status, command string
		valid           bool
	}{
		{"implemented", "demo features", false},
		{"implemented", "demo features list", true},
		{"tested", "demo features", false},
		{"tested", "demo features list", true},
		{"blocked", "", false},
		{"blocked", "demo later", true},
		{"missing", "", true},
	} {
		job := records.Job{Class: "command", Status: tc.status, Command: tc.command}
		if err := checkCommandJobs([]records.Job{job}, commands); (err == nil) != tc.valid {
			t.Errorf("%+v: %v", tc, err)
		}
	}
}
