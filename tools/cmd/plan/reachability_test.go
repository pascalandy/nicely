package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCheckReachabilityAndTemplateLinks(t *testing.T) {
	t.Run("orphaned contract doc fails", func(t *testing.T) {
		root := repository(t)
		write(t, filepath.Join(root, "AGENTS.md"), "# AGENTS.md\n")
		write(t, filepath.Join(root, "docs", "reference", "contract.md"), "# Contract\n\n- [Usage](contract/usage.md)\n")
		write(t, filepath.Join(root, "docs", "reference", "contract", "usage.md"), "# Usage\n")
		write(t, filepath.Join(root, "docs", "reference", "contract", "orphan.md"), "# Orphan\n")
		var out strings.Builder
		if err := run([]string{"check", root}, &out); err == nil {
			t.Fatal("check passed with an orphaned contract doc")
		}
		if !strings.Contains(out.String(), "docs/reference/contract/orphan.md: unreachable") {
			t.Errorf("unexpected output:\n%s", out.String())
		}
	})

	for _, folder := range []string{"tutorial", "how-to", "reference", "north-star"} {
		t.Run("orphaned "+folder+" page fails", func(t *testing.T) {
			root := repository(t)
			write(t, filepath.Join(root, "AGENTS.md"), "# AGENTS.md\n")
			write(t, filepath.Join(root, "README.md"), "[Docs](docs/INDEX.md)\n")
			write(t, filepath.Join(root, "docs", "INDEX.md"), "# Docs\n")
			write(t, filepath.Join(root, "docs", folder, "stray.md"), "# Stray\n")
			var out strings.Builder
			if err := run([]string{"check", root}, &out); err == nil {
				t.Fatal("check passed with an orphaned page")
			}
			if !strings.Contains(out.String(), "docs/"+folder+"/stray.md: unreachable") {
				t.Errorf("unexpected output:\n%s", out.String())
			}
		})
	}

	t.Run("hidden cache dir inside transcript is ignored", func(t *testing.T) {
		root := repository(t)
		write(t, filepath.Join(root, "AGENTS.md"), "# AGENTS.md\n")
		write(t, filepath.Join(root, "providers", "transcript", "spec.md"), "# Spec\n")
		write(t, filepath.Join(root, "providers", "transcript", "python", ".pytest_cache", "README.md"), "# Cache\n")
		var out strings.Builder
		if err := run([]string{"check", root}, &out); err != nil {
			t.Fatalf("hidden cache dir failed check: %v\n%s", err, out.String())
		}
	})

	t.Run("template .agents and .md.jinja links resolve and catch broken links", func(t *testing.T) {
		root := repository(t)
		write(t, filepath.Join(root, "AGENTS.md"), "# AGENTS.md\n")
		dir := filepath.Join(root, "template", ".agents", "skills", "demo")
		write(t, filepath.Join(dir, "update.md.jinja"), "# Update\n\n## Steps\n\nSee [skill](SKILL.md).\n")
		write(t, filepath.Join(dir, "SKILL.md"), "Read [update](update.md#steps).\n")
		var out strings.Builder
		if err := run([]string{"check", root}, &out); err != nil {
			t.Fatalf("jinja template link failed: %v\n%s", err, out.String())
		}
		write(t, filepath.Join(dir, "update.md.jinja"), "# Update\n\nSee [gone](missing.md).\n")
		out.Reset()
		if err := run([]string{"check", root}, &out); err == nil {
			t.Fatal("broken outgoing link in .md.jinja passed")
		}
		if !strings.Contains(out.String(), "template/.agents/skills/demo/update.md.jinja:3: the link missing.md points to a missing file") {
			t.Errorf("unexpected output:\n%s", out.String())
		}
		if err := os.Remove(filepath.Join(dir, "update.md.jinja")); err != nil {
			t.Fatal(err)
		}
		write(t, filepath.Join(dir, "SKILL.md"), "Read [gone](missing.md).\n")
		out.Reset()
		if err := run([]string{"check", root}, &out); err == nil {
			t.Fatal("broken template .agents link passed")
		}
		if !strings.Contains(out.String(), "template/.agents/skills/demo/SKILL.md:1: the link missing.md points to a missing file") {
			t.Errorf("unexpected output:\n%s", out.String())
		}
	})
}

func TestCheckStartupBudgetAndAudit(t *testing.T) {
	root := repository(t)
	write(t, filepath.Join(root, "RULES.md"), "# Rules\n")
	write(t, filepath.Join(root, "AGENTS.md"), "# AGENTS.md\n\n| Question | File | Read when |\n|---|---|---|\n| Vision | [vision](docs/north-star/2-vision.md) | Every session |\n")
	write(t, filepath.Join(root, "docs", "north-star", "2-vision.md"), strings.Repeat("word ", 7000)+"\n")

	var out strings.Builder
	if err := run([]string{"check", root}, &out); err == nil {
		t.Fatal("check passed over startup token budget")
	}
	if !strings.Contains(out.String(), "mandatory startup reading totals") {
		t.Errorf("unexpected output:\n%s", out.String())
	}

	out.Reset()
	if err := run([]string{"audit", root}, &out); err == nil {
		t.Fatal("audit returned nil error when startup budget failed")
	}
	if !strings.Contains(out.String(), "Doc checks:            FAIL") {
		t.Errorf("audit lacked FAIL:\n%s", out.String())
	}

	write(t, filepath.Join(root, "docs", "north-star", "2-vision.md"), "# Vision\n")
	write(t, filepath.Join(root, "template", "broken.md.jinja"), "See [gone](missing.md).\n")
	out.Reset()
	if err := run([]string{"audit", root}, &out); err == nil {
		t.Fatal("audit passed with a broken template link")
	}
	if !strings.Contains(out.String(), "template/broken.md.jinja:1: the link missing.md points to a missing file") {
		t.Errorf("audit missed broken template link:\n%s", out.String())
	}

	if err := os.Remove(filepath.Join(root, "template", "broken.md.jinja")); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	if err := run([]string{"audit", root}, &out); err != nil {
		t.Fatalf("audit failed: %v\n%s", err, out.String())
	}
	if !strings.Contains(out.String(), "Doc checks:            PASS") {
		t.Errorf("audit lacked PASS:\n%s", out.String())
	}
}
