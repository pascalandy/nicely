package live

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/pascalandy/nicely/tools/cmd/distill/records"
)

const bubblewrap = "/usr/bin/bwrap"

// sandboxReady refuses a system that cannot confine the provider. The runner never falls back to a host command.
func sandboxReady(ctx context.Context) error {
	if runtime.GOOS != "linux" {
		return fmt.Errorf("live proof requires Linux with bubblewrap")
	}
	probe := exec.CommandContext(ctx, bubblewrap, "--unshare-all", "--ro-bind", "/usr", "/usr", "--symlink", "usr/lib", "/lib", "--symlink", "usr/lib64", "/lib64", "/usr/bin/true")
	probe.Env = []string{}
	if err := probe.Run(); err != nil {
		return fmt.Errorf("live proof requires a working %s: %w", bubblewrap, err)
	}
	return nil
}

// confined refuses a program that the sandbox cannot read. A link in a trusted folder can lead out of /usr.
func confined(program string) error {
	if !strings.HasPrefix(filepath.Clean(program), "/usr/") {
		return fmt.Errorf("the trusted program must resolve inside /usr, where the sandbox reads it")
	}
	return nil
}

// jobCommands reads the command of each required job from the pinned progress record.
// The reviewed record binds a job to its command. The plan cannot prove a job with another one.
func jobCommands(stage string, b Binding) (map[string]string, error) {
	file := filepath.Join("providers", b.Tool, "progress.toml")
	data, err := os.ReadFile(filepath.Join(stage, file))
	if err != nil {
		return nil, fmt.Errorf("%s: commit the progress record of the candidate", file)
	}
	progress, ds := records.DecodeProgress("progress.toml", data)
	if len(ds) > 0 {
		return nil, fmt.Errorf("%s: %v", file, ds[0])
	}
	commands := map[string]string{}
	for job := range b.Required {
		found := false
		for _, row := range progress.Jobs {
			if row.ID != job {
				continue
			}
			found = true
			if row.Class != "internal" {
				if row.Command == "" {
					return nil, fmt.Errorf("%s: name the command of job %s", file, job)
				}
				commands[job] = row.Command
			}
		}
		if !found {
			return nil, fmt.Errorf("%s: add a row for job %s", file, job)
		}
	}
	return commands, nil
}
