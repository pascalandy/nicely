package live

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/BurntSushi/toml"

	"github.com/pascalandy/nicely/tools/cmd/distill/workspace"
)

// The only probes that the runner sends to a program. Each one only asks for the version.
var probes = []string{"--version", "-version", "-V", "-v", "-ver", "version"}

// ownProbes holds the version probe of a program that refuses all of probes. No other program may use it.
// "7z i" lists the version and the formats that are built in. It opens no archive and writes no file.
var ownProbes = map[string]string{"7z": "i"}

// probeOf reads the probe that the pinned manifest declares for the approved program.
// A manifest cannot choose other arguments: the probe runs before any check of an effect.
func probeOf(manifest []byte, executable string) (string, error) {
	var declared struct {
		Programs map[string]struct{ Probe []string }
	}
	if err := toml.Unmarshal(manifest, &declared); err != nil {
		return "", fmt.Errorf("read the pinned manifest: %w", err)
	}
	entry, ok := declared.Programs[executable]
	switch {
	case !ok:
		return "", fmt.Errorf("the manifest must declare the program %s", executable)
	case entry.Probe == nil:
		return probes[0], nil
	case len(entry.Probe) == 1 && ownProbes[executable] != "" && entry.Probe[0] == ownProbes[executable]:
		return entry.Probe[0], nil
	case len(entry.Probe) != 1 || !slices.Contains(probes, entry.Probe[0]):
		return "", fmt.Errorf("unsupported version probe; use one of %s", strings.Join(probes, ", "))
	}
	return entry.Probe[0], nil
}

// releasePrefix holds the prefix that a program writes before its release, as in "ffmpeg version n9.1".
// Without it, the first number would be the version of a library of FFmpeg.
var releasePrefix = map[string]string{"ffmpeg": "n", "ffprobe": "n", "ffplay": "n", "go": "go"}

// versionIn returns the first word that starts with two numbers joined by a dot.
// A program that stands in for Ispell names the version of Ispell first, as in "Ispell Version 3.2.06 (but really Hunspell 1.7.6)".
// The text after its own name counts there.
// It accepts a leading v/V, such as v1.6.0, and the name of the approved program, such as jq-1.8.2.
// One dot that ends a sentence is no part of it, such as in "potrace 1.16. Copyright".
// The rest of the word is the version, so 1.2.3-rc1 never passes for 1.2.3.
func versionIn(text, executable string) string {
	if at := regexp.MustCompile(`(?i)\(but really ` + regexp.QuoteMeta(executable) + ` `).FindStringIndex(text); at != nil {
		text = text[at[1]:]
	}
	for word := range strings.FieldsSeq(text) {
		word = strings.Trim(strings.TrimSuffix(word, "."), "(),;:")
		word = strings.TrimPrefix(word, executable+"-")
		word = strings.TrimPrefix(word, releasePrefix[executable])
		word = strings.TrimPrefix(word, "v")
		word = strings.TrimPrefix(word, "V")
		rest := strings.TrimLeft(word, "0123456789")
		if rest != word && strings.HasPrefix(rest, ".") && len(rest) > 1 && rest[1] >= '0' && rest[1] <= '9' {
			return word
		}
	}
	return ""
}

// checkVersion requires that the trusted program prints the version of the approved inventory.
// The probe runs in the sandbox of the provider. A program can be a script, so its PATH holds the system programs.
func checkVersion(ctx context.Context, w *workspace.Workspace, b Binding, stage, program string, settings ...string) error {
	manifest, err := os.ReadFile(filepath.Join(stage, "providers", b.Tool, "manifest.toml"))
	if err != nil {
		return err
	}
	arg, err := probeOf(manifest, b.Executable)
	if err != nil {
		return err
	}
	var stdout, stderr bytes.Buffer
	args, err := confinement(w, slices.Concat(settings, []string{program})...)
	if err != nil {
		return err
	}
	args = append(args, "--bind", w.Target(), w.Target(), "--chdir", w.Target(), "--", program, arg)
	probe := exec.CommandContext(ctx, args[0], args[1:]...)
	probe.Dir, probe.Env, probe.Stdout, probe.Stderr = w.Target(), append(w.Environment(), "PATH=/usr/bin"), &stdout, &stderr
	err = probe.Run()
	version := versionIn(stdout.String(), b.Executable)
	if version == "" {
		version = versionIn(stderr.String(), b.Executable)
	}
	if err != nil || version != b.Version {
		return fmt.Errorf("upstream version %q differs from the approved inventory %q", version, b.Version)
	}
	entries, err := os.ReadDir(w.Target())
	if err != nil || len(entries) != 0 {
		return fmt.Errorf("the version probe left files in the owned target")
	}
	return nil
}
