// Package migration converts the seven historical distillation snapshots without running providers.
package migration

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io/fs"
	"strings"

	"github.com/pascalandy/nicely/tools/cmd/distill/records"
)

// Pin the exact decisions at 9d7817a0. A later deletion must never shrink an "all" selection.
var baseline = map[string]struct{ executable, sha256 string }{
	"autoeditor": {"auto-editor", "76dc3cd530fbad480c19c9dac2baf266227f4b5ab98960987e291ca3a4a4e2b6"},
	"editly":     {"editly", "44515b48ae602a084f2a00d11a0d0e29848f415aa3708af35d8732e7468d58f1"},
	"ffmpeg":     {"ffmpeg", "27048e50f64a44cd1239af94913ecfce406dfede5f112496a0a648b48308fba5"},
	"handbrake":  {"HandBrakeCLI", "defd015139217cbe300891744927f8da67eea8ceea618194c21767e1b609720d"},
	"mpv":        {"mpv", "5e8fa1cf25838f718a8b1f3f4a1a24e979139a6f12ef9775f30d5470d048533a"},
	"qpdf":       {"qpdf", "b94937489cd71d0b18ee84594189a97c530788e303b7911de2b44f3fb8adf544"},
	"subliminal": {"subliminal", "03826306cccdd44bbff52027b462f5383ec90d631e0d13d41bdb6a18a1a91420"},
}

const versions = "format_version = 1\ncontract_version = 1\n"

func digest(data []byte) string { return fmt.Sprintf("%x", sha256.Sum256(data)) }

// Convert reads one provider directory. The caller stages the returned files separately for review.
// The saved source describes historical operations only. It does not establish current manual coverage.
func Convert(name string, files fs.FS) (map[string][]byte, error) {
	raw, err := fs.ReadFile(files, "progress.toml")
	if err != nil {
		return nil, err
	}
	if digest(raw) != baseline[name].sha256 {
		return nil, fmt.Errorf("%s: restore progress.toml from 9d7817a0", name)
	}
	old, ds := records.DecodeProgress("progress.toml", raw)
	if len(ds) > 0 {
		return nil, fmt.Errorf("%s: %v", name, ds)
	}
	var report []entry
	var items, selected []string
	var version string
	for _, job := range old.Jobs {
		items = append(items, job.ID)
		if job.Status == "tested" {
			version = job.ToolVersion
			selected = append(selected, job.ID)
		}
		report = append(report, inspect(name, files, job))
	}
	data, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return nil, err
	}
	inv := inventory(name, version, items, old.Jobs)
	w := old.Waves[0]
	sel := []byte(fmt.Sprintf(versions+"inventory_sha256 = %q\nrequest = %q\n\n[[waves]]\nid = %d\nchosen = %q\nselected = %s\n",
		digest(inv), w.Chosen, w.ID, w.Chosen, array(selected)))
	pin := digest(sel)
	return map[string][]byte{
		"source-progress.toml": raw,
		"inventory.toml":       inv,
		"selection.toml":       sel,
		"selection.sha256":     []byte(pin + "\n"),
		"progress.toml":        progress(raw, old.Skill, pin),
		"migration.json":       append(data, '\n'),
	}, nil
}

func array(values []string) string {
	if len(values) == 0 {
		return "[]"
	}
	data, _ := json.Marshal(values)
	return string(data)
}

func inventory(name, version string, items []string, jobs []records.Job) []byte {
	src := baseline[name]
	var b strings.Builder
	fmt.Fprintf(&b, versions+`
[tool]
requested = %q
executable = %q
public_name = %q
version = %q

[[sources]]
id = "historical-progress"
kind = "docs"
revision = "9d7817a0"
location = "source-progress.toml"
sha256 = %q
items = %s
`, src.executable, src.executable, name, version, src.sha256, array(items))
	for _, j := range jobs {
		class, target := j.Class, "result"
		if j.Reason != "" {
			class, target = "command", "exclusion"
		} else if class == "internal" {
			target = "internal"
		}
		var deps []string
		// The contract example documents this dependency. The legacy rows encode no other edges.
		if name == "qpdf" && j.ID == "page-select" {
			deps = []string{"tuning-password-file"}
		}
		fmt.Fprintf(&b, "\n[[jobs]]\nid = %q\nclass = %q\ndepends_on = %s\n", j.ID, class, array(deps))
		if j.Reason != "" {
			fmt.Fprintf(&b, "reason = %q\n", j.Reason)
		}
		fmt.Fprintf(&b, `
[[coverage]]
id = %q
source_id = "historical-progress"
kind = "operation"
source = %q
flags = %s
target = %q
job = %q
`, j.ID, j.Source, array(j.Flags), target, j.ID)
	}
	return []byte(b.String())
}

// Preserve row order, comments and formatting in the seven pinned inputs.
func progress(raw []byte, skill, pin string) []byte {
	var b strings.Builder
	fmt.Fprintf(&b, versions+"skill = %q\nselection_sha256 = %q\n", skill, pin)
	_, rows, _ := strings.Cut(string(raw), "chosen = \"all\"\n")
	for line := range strings.SplitAfterSeq(rows, "\n") {
		switch {
		case strings.HasPrefix(line, "tool_version = "), strings.HasPrefix(line, "evidence = "):
			continue
		case line == "status = \"tested\"\n":
			line = "status = \"implemented\"\n"
		}
		b.WriteString(line)
	}
	return []byte(b.String())
}
