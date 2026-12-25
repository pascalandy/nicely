package main

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestCheckProviderParity(t *testing.T) {
	base := func(t *testing.T, table string) string {
		t.Helper()
		root := repository(t)
		write(t, filepath.Join(root, "AGENTS.md"), "# AGENTS.md\n")
		write(t, filepath.Join(root, "README.md"), "[Docs](docs/INDEX.md)\n")
		write(t, filepath.Join(root, "docs", "INDEX.md"), "[Providers](reference/providers.md) [Commands](reference/commands.md)\n")
		write(t, filepath.Join(root, "docs", "reference", "commands.md"), "# Commands\n\n## Bundled skills\n\n| Skill | When |\n|---|---|\n")
		write(t, filepath.Join(root, "providers", "skill", "manifest.toml"), "domain = \"skill\"\n")
		write(t, filepath.Join(root, "providers", "agent", "manifest.toml"), "domain = \"agent\"\n\n[programs.codex]\n")
		write(t, filepath.Join(root, "providers", "agent", "cmd", "ncly-agent", "main.go"), "package main\n")
		write(t, filepath.Join(root, "providers", "autoeditor", "manifest.toml"),
			"domain = \"autoeditor\"\n\n[programs.auto-editor]\n\n[programs.yt-dlp]\nconditional = true\n\n[keys.autoeditor]\noptional = true\n")
		write(t, filepath.Join(root, "providers", "autoeditor", "cmd", "ncly-autoeditor", "main.go"), "package main\n")
		write(t, filepath.Join(root, "docs", "reference", "providers.md"), "# Providers\n\n## First-party providers\n\n"+table)
		return root
	}

	header := "| Provider | Kind | Required programs | Conditional programs | Keys |\n|---|---|---|---|---|\n"

	t.Run("matching providers, conditional programs, and optional keys pass", func(t *testing.T) {
		root := base(t, header+
			"| `agent` | external | `codex` | none | none |\n"+
			"| `autoeditor` | external | `auto-editor` | `yt-dlp` | `autoeditor` (optional) |\n"+
			"| `skill` | bundled | none | none | none |\n")
		var out strings.Builder
		if err := run([]string{"check", root}, &out); err != nil {
			t.Fatalf("%v\n%s", err, out.String())
		}
	})

	t.Run("missing provider fails", func(t *testing.T) {
		root := base(t, header+
			"| `autoeditor` | external | `auto-editor` | `yt-dlp` | `autoeditor` (optional) |\n"+
			"| `skill` | bundled | none | none | none |\n")
		var out strings.Builder
		if err := run([]string{"check", root}, &out); err == nil {
			t.Fatal("check passed with a missing provider")
		}
		if !strings.Contains(out.String(), `missing provider "agent"`) {
			t.Errorf("unexpected output:\n%s", out.String())
		}
	})

	t.Run("extra provider fails", func(t *testing.T) {
		root := base(t, header+
			"| `agent` | external | `codex` | none | none |\n"+
			"| `autoeditor` | external | `auto-editor` | `yt-dlp` | `autoeditor` (optional) |\n"+
			"| `ghost` | external | none | none | none |\n"+
			"| `skill` | bundled | none | none | none |\n")
		var out strings.Builder
		if err := run([]string{"check", root}, &out); err == nil {
			t.Fatal("check passed with an extra provider")
		}
		if !strings.Contains(out.String(), `lists provider "ghost"`) {
			t.Errorf("unexpected output:\n%s", out.String())
		}
	})

	t.Run("wrong kind fails", func(t *testing.T) {
		root := base(t, header+
			"| `agent` | bundled | `codex` | none | none |\n"+
			"| `autoeditor` | external | `auto-editor` | `yt-dlp` | `autoeditor` (optional) |\n"+
			"| `skill` | bundled | none | none | none |\n")
		var out strings.Builder
		if err := run([]string{"check", root}, &out); err == nil {
			t.Fatal("check passed with wrong provider kind")
		}
		if !strings.Contains(out.String(), `provider "agent" has kind "bundled", want "external"`) {
			t.Errorf("unexpected output:\n%s", out.String())
		}
	})

	t.Run("conditional program listed as required fails", func(t *testing.T) {
		root := base(t, header+
			"| `agent` | external | `codex` | none | none |\n"+
			"| `autoeditor` | external | `auto-editor`, `yt-dlp` | none | `autoeditor` (optional) |\n"+
			"| `skill` | bundled | none | none | none |\n")
		var out strings.Builder
		if err := run([]string{"check", root}, &out); err == nil {
			t.Fatal("check passed with conditional program listed as required")
		}
		if !strings.Contains(out.String(), `provider "autoeditor" has required programs`) {
			t.Errorf("unexpected output:\n%s", out.String())
		}
	})

	t.Run("optional key missing optional marker fails", func(t *testing.T) {
		root := base(t, header+
			"| `agent` | external | `codex` | none | none |\n"+
			"| `autoeditor` | external | `auto-editor` | `yt-dlp` | `autoeditor` |\n"+
			"| `skill` | bundled | none | none | none |\n")
		var out strings.Builder
		if err := run([]string{"check", root}, &out); err == nil {
			t.Fatal("check passed when optional key lost optional marker")
		}
		if !strings.Contains(out.String(), `provider "autoeditor" has keys [autoeditor], want [autoeditor (optional)]`) {
			t.Errorf("unexpected output:\n%s", out.String())
		}
	})

	t.Run("unquoted or malformed program cell fails", func(t *testing.T) {
		root := base(t, header+
			"| `agent` | external | `codex` and `curl` | curl | none |\n"+
			"| `autoeditor` | external | `auto-editor` | `yt-dlp` | `autoeditor` (optional) |\n"+
			"| `skill` | bundled | none | none | none |\n")
		var out strings.Builder
		if err := run([]string{"check", root}, &out); err == nil {
			t.Fatal("check passed with unquoted or malformed program names")
		}
		if !strings.Contains(out.String(), `provider "agent" has conditional programs [curl], want []`) ||
			!strings.Contains(out.String(), `provider "agent" has required programs`) {
			t.Errorf("unexpected output:\n%s", out.String())
		}
	})

	t.Run("missing providers doc fails when manifests exist", func(t *testing.T) {
		root := repository(t)
		write(t, filepath.Join(root, "AGENTS.md"), "# AGENTS.md\n")
		write(t, filepath.Join(root, "providers", "agent", "manifest.toml"), "domain = \"agent\"\n")
		var out strings.Builder
		if err := run([]string{"check", root}, &out); err == nil {
			t.Fatal("check passed with missing docs/reference/providers.md")
		}
		if !strings.Contains(out.String(), "docs/reference/providers.md: missing first-party provider reference") {
			t.Errorf("unexpected output:\n%s", out.String())
		}
	})
}

func TestCheckBundledSkillParity(t *testing.T) {
	setup := func(t *testing.T) string {
		t.Helper()
		root := repository(t)
		write(t, filepath.Join(root, "AGENTS.md"), "# AGENTS.md\n")
		write(t, filepath.Join(root, "README.md"), "[Docs](docs/INDEX.md)\n")
		write(t, filepath.Join(root, "docs", "INDEX.md"), "[Commands](reference/commands.md) [Providers](reference/providers.md)\n")
		write(t, filepath.Join(root, "docs", "reference", "providers.md"), "# Providers\n\n## First-party providers\n\n| Provider | Kind | Required programs | Conditional programs | Keys |\n|---|---|---|---|---|\n")
		return root
	}

	t.Run("missing bundled skill fails", func(t *testing.T) {
		root := setup(t)
		write(t, filepath.Join(root, "providers", "skill", "nicely", "SKILL.md"), "# Nicely\n")
		write(t, filepath.Join(root, "providers", "skill", "nicely-auth", "SKILL.md"), "# Auth\n")
		write(t, filepath.Join(root, "docs", "reference", "commands.md"), "# Commands\n\n## Bundled skills\n\n| Skill | When |\n|---|---|\n| `nicely` | Always |\n")

		var out strings.Builder
		if err := run([]string{"check", root}, &out); err == nil {
			t.Fatal("check passed with a missing bundled skill")
		}
		if !strings.Contains(out.String(), `missing bundled skill "nicely-auth"`) {
			t.Errorf("unexpected output:\n%s", out.String())
		}
	})

	t.Run("disappearing bundled skills fail when documented", func(t *testing.T) {
		root := setup(t)
		write(t, filepath.Join(root, "docs", "reference", "commands.md"), "# Commands\n\n## Bundled skills\n\n| Skill | When |\n|---|---|\n| `nicely` | Always |\n")

		var out strings.Builder
		if err := run([]string{"check", root}, &out); err == nil {
			t.Fatal("check passed when all bundled skills disappeared")
		}
		if !strings.Contains(out.String(), `lists bundled skill "nicely"`) {
			t.Errorf("unexpected output:\n%s", out.String())
		}
	})

	t.Run("missing commands doc fails when bundled skills exist", func(t *testing.T) {
		root := repository(t)
		write(t, filepath.Join(root, "AGENTS.md"), "# AGENTS.md\n")
		write(t, filepath.Join(root, "providers", "skill", "nicely", "SKILL.md"), "# Nicely\n")

		var out strings.Builder
		if err := run([]string{"check", root}, &out); err == nil {
			t.Fatal("check passed with missing docs/reference/commands.md")
		}
		if !strings.Contains(out.String(), "docs/reference/commands.md: missing bundled skills reference") {
			t.Errorf("unexpected output:\n%s", out.String())
		}
	})

	t.Run("non-nicely skill folder is ignored to match embed pattern", func(t *testing.T) {
		root := setup(t)
		write(t, filepath.Join(root, "providers", "skill", "nicely", "SKILL.md"), "# Nicely\n")
		write(t, filepath.Join(root, "providers", "skill", "other", "SKILL.md"), "# Other\n")
		write(t, filepath.Join(root, "docs", "reference", "commands.md"), "# Commands\n\n## Bundled skills\n\n| Skill | When |\n|---|---|\n| `nicely` | Always |\n")

		var out strings.Builder
		if err := run([]string{"check", root}, &out); err != nil {
			t.Fatalf("non-nicely folder failed bundled skill parity: %v\n%s", err, out.String())
		}
	})
}
