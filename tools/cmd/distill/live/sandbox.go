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
	"github.com/pascalandy/nicely/tools/cmd/distill/workspace"
)

const bubblewrap = "/usr/bin/bwrap"

// accounts is the whole /etc/passwd of the sandbox. Some programs stop when their user has no entry.
// It is the same on each machine and tells nothing about the caller.
const accounts = "nicely:x:1000:1000:Nicely:/tmp:/usr/bin/sh\n"

func accountsFile(w *workspace.Workspace) string { return filepath.Join(w.Dir(), "tmp", "passwd") }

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

// confinement starts the command line of each program that a proof runs: the version probe and the provider.
// It gives no network. The program reads /usr and the visible paths. Its /tmp and its home folders start empty.
// The caller adds the one folder that the program can write.
func confinement(w *workspace.Workspace, visible ...string) ([]string, error) {
	if err := os.WriteFile(accountsFile(w), []byte(accounts), 0o600); err != nil {
		return nil, err
	}
	args := []string{
		bubblewrap, "--unshare-all", "--new-session", "--die-with-parent", "--proc", "/proc", "--dev", "/dev", "--tmpfs", "/tmp", "--setenv", "TMPDIR", "/tmp",
		"--ro-bind", "/usr", "/usr", "--symlink", "usr/lib", "/lib", "--symlink", "usr/lib64", "/lib64", "--symlink", "usr/bin", "/bin", "--symlink", "usr/sbin", "/sbin", "--tmpfs", "/etc", "--ro-bind-try", "/etc/ld.so.cache", "/etc/ld.so.cache",
		"--uid", "1000", "--gid", "1000", "--ro-bind", accountsFile(w), "/etc/passwd",
	}
	for _, path := range visible {
		args = append(args, "--ro-bind", path, path)
	}
	// /etc is a mount of its own, closed once it is complete. So no program can add a file there, or move it away and fake it.
	args = append(args, "--remount-ro", "/etc")
	for _, name := range []string{"home", "config", "data", "state", "cache"} {
		args = append(args, "--tmpfs", filepath.Join(w.Dir(), name))
	}
	return args, nil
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
