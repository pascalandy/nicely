package main

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestCheckProviderParity(t *testing.T) {
	base := func(t *testing.T, table string) string {
		t.Helper()
		root := repository(t, nil)
		write(t, filepath.Join(root, "AGENTS.md"), "# AGENTS.md\n")
		write(t, filepath.Join(root, "README.md"), "[Docs](docs/README.md)\n")
		write(t, filepath.Join(root, "docs", "README.md"), "[Providers](providers.md)\n")
		write(t, filepath.Join(root, "providers", "skill", "manifest.toml"), "domain = \"skill\"\n")
		write(t, filepath.Join(root, "providers", "agent", "manifest.toml"), "domain = \"agent\"\n")
		write(t, filepath.Join(root, "providers", "agent", "cmd", "ncly-agent", "main.go"), "package main\n")
		write(t, filepath.Join(root, "docs", "providers.md"), "# Providers\n\n## First-party providers\n\n"+table)
		return root
	}

	t.Run("matching providers pass", func(t *testing.T) {
		root := base(t, "| Provider | Kind |\n|---|---|\n| `agent` | external |\n| `skill` | bundled |\n")
		var out strings.Builder
		if err := run([]string{"check", root}, &out); err != nil {
			t.Fatalf("%v\n%s", err, out.String())
		}
	})

	t.Run("missing provider fails", func(t *testing.T) {
		root := base(t, "| Provider | Kind |\n|---|---|\n| `skill` | bundled |\n")
		var out strings.Builder
		if err := run([]string{"check", root}, &out); err == nil {
			t.Fatal("check passed with a missing provider")
		}
		if !strings.Contains(out.String(), `missing provider "agent"`) {
			t.Errorf("unexpected output:\n%s", out.String())
		}
	})

	t.Run("extra provider fails", func(t *testing.T) {
		root := base(t, "| Provider | Kind |\n|---|---|\n| `agent` | external |\n| `ghost` | external |\n| `skill` | bundled |\n")
		var out strings.Builder
		if err := run([]string{"check", root}, &out); err == nil {
			t.Fatal("check passed with an extra provider")
		}
		if !strings.Contains(out.String(), `lists provider "ghost"`) {
			t.Errorf("unexpected output:\n%s", out.String())
		}
	})

	t.Run("wrong kind fails", func(t *testing.T) {
		root := base(t, "| Provider | Kind |\n|---|---|\n| `agent` | bundled |\n| `skill` | bundled |\n")
		var out strings.Builder
		if err := run([]string{"check", root}, &out); err == nil {
			t.Fatal("check passed with wrong provider kind")
		}
		if !strings.Contains(out.String(), `provider "agent" has kind "bundled", want "external"`) {
			t.Errorf("unexpected output:\n%s", out.String())
		}
	})
}

func TestCheckBundledSkillParity(t *testing.T) {
	root := repository(t, nil)
	write(t, filepath.Join(root, "AGENTS.md"), "# AGENTS.md\n")
	write(t, filepath.Join(root, "README.md"), "[Docs](docs/README.md)\n")
	write(t, filepath.Join(root, "docs", "README.md"), "[Commands](commands.md)\n")
	write(t, filepath.Join(root, "providers", "skill", "nicely", "SKILL.md"), "# Nicely\n")
	write(t, filepath.Join(root, "providers", "skill", "nicely-auth", "SKILL.md"), "# Auth\n")
	write(t, filepath.Join(root, "docs", "commands.md"), "# Commands\n\n## Bundled skills\n\n| Skill | When |\n|---|---|\n| `nicely` | Always |\n")

	var out strings.Builder
	if err := run([]string{"check", root}, &out); err == nil {
		t.Fatal("check passed with a missing bundled skill")
	}
	if !strings.Contains(out.String(), `missing bundled skill "nicely-auth"`) {
		t.Errorf("unexpected output:\n%s", out.String())
	}
}

func TestCheckReachabilityAndTemplateLinks(t *testing.T) {
	t.Run("orphaned contract doc fails", func(t *testing.T) {
		root := repository(t, nil)
		write(t, filepath.Join(root, "AGENTS.md"), "# AGENTS.md\n")
		write(t, filepath.Join(root, "docs", "north-star", "contract.md"), "# Contract\n\n- [Usage](contract/usage.md)\n")
		write(t, filepath.Join(root, "docs", "north-star", "contract", "usage.md"), "# Usage\n")
		write(t, filepath.Join(root, "docs", "north-star", "contract", "orphan.md"), "# Orphan\n")
		var out strings.Builder
		if err := run([]string{"check", root}, &out); err == nil {
			t.Fatal("check passed with an orphaned contract doc")
		}
		if !strings.Contains(out.String(), "docs/north-star/contract/orphan.md: unreachable") {
			t.Errorf("unexpected output:\n%s", out.String())
		}
	})

	t.Run("orphaned user doc fails", func(t *testing.T) {
		root := repository(t, nil)
		write(t, filepath.Join(root, "AGENTS.md"), "# AGENTS.md\n")
		write(t, filepath.Join(root, "README.md"), "[Docs](docs/README.md)\n")
		write(t, filepath.Join(root, "docs", "README.md"), "# Docs\n")
		write(t, filepath.Join(root, "docs", "stray.md"), "# Stray\n")
		var out strings.Builder
		if err := run([]string{"check", root}, &out); err == nil {
			t.Fatal("check passed with an orphaned user doc")
		}
		if !strings.Contains(out.String(), "docs/stray.md: unreachable") {
			t.Errorf("unexpected output:\n%s", out.String())
		}
	})

	t.Run("hidden cache dir inside transcript is ignored", func(t *testing.T) {
		root := repository(t, nil)
		write(t, filepath.Join(root, "AGENTS.md"), "# AGENTS.md\n")
		write(t, filepath.Join(root, "providers", "transcript", "spec.md"), "# Spec\n")
		write(t, filepath.Join(root, "providers", "transcript", "python", ".pytest_cache", "README.md"), "# Cache\n")
		var out strings.Builder
		if err := run([]string{"check", root}, &out); err != nil {
			t.Fatalf("hidden cache dir failed check: %v\n%s", err, out.String())
		}
	})

	t.Run("template .agents link resolves jinja and catches missing", func(t *testing.T) {
		root := repository(t, nil)
		write(t, filepath.Join(root, "AGENTS.md"), "# AGENTS.md\n")
		dir := filepath.Join(root, "template", ".agents", "skills", "demo")
		write(t, filepath.Join(dir, "update.md.jinja"), "# Update\n\n## Steps\n")
		write(t, filepath.Join(dir, "SKILL.md"), "Read [update](update.md#steps).\n")
		var out strings.Builder
		if err := run([]string{"check", root}, &out); err != nil {
			t.Fatalf("jinja template link failed: %v\n%s", err, out.String())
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
	root := repository(t, nil)
	write(t, filepath.Join(root, "RULES.md"), "# Rules\n")
	write(t, filepath.Join(root, "AGENTS.md"), "# AGENTS.md\n\n| Question | File | Read when |\n|---|---|---|\n| Vision | [vision](docs/vision.md) | Every session |\n")
	write(t, filepath.Join(root, "docs", "vision.md"), strings.Repeat("word ", 7000)+"\n")

	var out strings.Builder
	if err := run([]string{"check", root}, &out); err == nil {
		t.Fatal("check passed over startup token budget")
	}
	if !strings.Contains(out.String(), "mandatory startup reading totals") {
		t.Errorf("unexpected output:\n%s", out.String())
	}

	write(t, filepath.Join(root, "docs", "vision.md"), "# Vision\n")
	out.Reset()
	if err := run([]string{"audit", root}, &out); err != nil {
		t.Fatalf("audit failed: %v\n%s", err, out.String())
	}
	if !strings.Contains(out.String(), "Truth gate:            PASS") {
		t.Errorf("audit lacked PASS:\n%s", out.String())
	}
}
