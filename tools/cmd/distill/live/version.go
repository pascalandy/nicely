package live

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"

	"github.com/BurntSushi/toml"

	"github.com/pascalandy/nicely/tools/cmd/distill/workspace"
)

// The first run of numbers joined by dots, as the SDK reads the version that a program prints.
var versionPattern = regexp.MustCompile(`[0-9]+(\.[0-9]+)+`)

// checkVersion runs the probe that the pinned manifest declares for the approved program.
// The version that the program prints must equal the approved inventory.
func checkVersion(ctx context.Context, w *workspace.Workspace, b Binding, stage, program string) error {
	var manifest struct {
		Programs map[string]struct{ Probe []string }
	}
	if _, err := toml.DecodeFile(filepath.Join(stage, "providers", b.Tool, "manifest.toml"), &manifest); err != nil {
		return fmt.Errorf("read the pinned manifest: %w", err)
	}
	entry, declared := manifest.Programs[b.Executable]
	if !declared {
		return fmt.Errorf("the manifest must declare the program %s", b.Executable)
	}
	args := entry.Probe
	if len(args) == 0 {
		args = []string{"--version"}
	}
	var stdout, stderr bytes.Buffer
	probe := exec.CommandContext(ctx, program, args...)
	probe.Dir, probe.Env, probe.Stdout, probe.Stderr = w.Target(), w.Environment(), &stdout, &stderr
	err := probe.Run()
	version := versionPattern.FindString(stdout.String())
	if version == "" {
		version = versionPattern.FindString(stderr.String())
	}
	if err != nil || version != b.Version {
		return fmt.Errorf("upstream version differs from the approved inventory")
	}
	entries, err := os.ReadDir(w.Target())
	if err != nil || len(entries) != 0 {
		return fmt.Errorf("the version probe left files in the owned target")
	}
	return nil
}
