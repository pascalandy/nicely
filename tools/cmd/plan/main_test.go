package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestRepositoryPlan checks the real repository docs, decisions, rule indexes,
// and doc-truth invariants.
func TestRepositoryPlan(t *testing.T) {
	var out strings.Builder
	if err := run([]string{"check", "../../.."}, &out); err != nil {
		t.Fatalf("%v\n%s", err, out.String())
	}
}

func TestCheckMilestones(t *testing.T) {
	root := repository(t)
	write(t, filepath.Join(root, "AGENTS.md"), "# AGENTS.md\n")
	write(t, filepath.Join(root, milestoneDir, "M99-new.md"), "# M99 New\n")
	var out strings.Builder
	if err := run([]string{"check", root}, &out); err == nil {
		t.Fatal("check passed an extra milestone file")
	}
	if !strings.Contains(out.String(), "only the 16 frozen milestone files may remain") {
		t.Errorf("unexpected output:\n%s", out.String())
	}
}

func TestCheckDecisions(t *testing.T) {
	index := "# Decisions\n\n| Decision | Title |\n|---|---|\n| [D001](D001-first.md) | First |\n"
	cases := []struct {
		name, file, text, want string
	}{
		{"no row in the index", "D002-second.md", "# D002 Second\n", "D002-second.md: the decision needs a row"},
		{"title of another number", "D002-second.md", "# D009 Second\n", "D002-second.md:1: the first line must be \"# D002 <title>\""},
		{"number taken twice", "D001-again.md", "# D001 Again\n", "uses the same number"},
		{"bad file name", "D2-second.md", "# D2 Second\n", "D2-second.md: the file name must look like D001-short-title.md"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := repository(t)
			dir := filepath.Join(root, "docs", "explanation", "decisions")
			write(t, filepath.Join(dir, "README.md"), index)
			write(t, filepath.Join(dir, "D001-first.md"), "# D001 First\n")
			write(t, filepath.Join(dir, tc.file), tc.text)
			var out strings.Builder
			if err := run([]string{"check", root}, &out); err == nil {
				t.Fatalf("check passed:\n%s", tc.text)
			}
			if !strings.Contains(out.String(), tc.want) {
				t.Errorf("check lacks %q:\n%s", tc.want, out.String())
			}
		})
	}
}

// repository returns an isolated temporary repository root for plan tests.
func repository(t *testing.T) string {
	t.Helper()
	return t.TempDir()
}

func edit(text, old, replacement string) string {
	if !strings.Contains(text, old) {
		panic("fixture lacks " + old)
	}
	return strings.Replace(text, old, replacement, 1)
}

func write(t *testing.T, name, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(name, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// sources writes code tables and fixture manifests for code-reference tests.
func sources(t *testing.T, root string) {
	t.Helper()
	write(t, filepath.Join(root, "docs", "reference", "contract", "exit-codes.md"), "# Exit codes\n\n| Code | Meaning |\n|---|---|\n| `78` | A human must act |\n")
	write(t, filepath.Join(root, "docs", "reference", "contract", "error-codes.md"), "# Error codes\n\n| Code | Exit | When |\n|---|---|---|\n| `USAGE_INVALID` | 2 | A bad flag |\n\n| Code | When |\n|---|---|\n| `CONFIG_UNKNOWN_KEY` | An unknown key |\n")
	write(t, filepath.Join(root, "providers", "demo", "spec.md"), "# Demo\n\n## Error codes\n\n| Code | Exit | When |\n|---|---|---|\n| `DEMO_BROKEN` | 1 | It broke |\n")
	write(t, filepath.Join(root, "providers", "demo", "spec", "codes.md"), "# Codes\n\n| Warning | When |\n|---|---|\n| `DEMO_SLOW` | It was slow |\n")
	write(t, filepath.Join(root, "testdata", "providers", "hello", "manifest.toml"), "domain = \"hello\"\n\n[[commands]]\npath = \"hello run\"\ncode = \"HELLO_NOT_AN_ERROR\"\n\n[[errors]]\ncode = \"HELLO_GRUMPY\"\nexit = 1\n")
}

func TestCheckCodesAndTypography(t *testing.T) {
	cases := []struct {
		name, file, text, want string
	}{
		{"unknown code after code", "docs/notes.md", "It fails with the code `HELLO_UNKNOWN`.\n", "docs/notes.md:1: no code table or fixture manifest defines the code HELLO_UNKNOWN"},
		{"unknown code after error code", "README.md", "# Read me\n\nIt answers the error code `DEMO_GONE`.\n", "README.md:3: no code table or fixture manifest defines the code DEMO_GONE"},
		{"unknown code after warning code", "providers/demo/SKILL.md", "Relay the warning code `DEMO_QUIET`.\n", "providers/demo/SKILL.md:1: no code table or fixture manifest defines the code DEMO_QUIET"},
		{"unknown code in a Code column", "providers/demo/notes.md", "| Id | Code | When |\n|---|---|---|\n| `demo.check` | `DEMO_LOST` | It warns |\n", "providers/demo/notes.md:3: no code table or fixture manifest defines the code DEMO_LOST"},
		{"unknown code in an errors example", "docs/explanation/vision.md", "An answer:\n\n```json\n{\"ok\":false,\"errors\":[{\"code\":\"RUNTIME_LOST\",\"message\":\"m\",\"hint\":\"h\"}]}\n```\n", "docs/explanation/vision.md:4: no code table or fixture manifest defines the code RUNTIME_LOST"},
		{"unknown code after a bracket in a string", "docs/explanation/vision.md", "```json\n{\"ok\":false,\"errors\":[{\"message\":\"Unexpected ]\",\"code\":\"DEMO_GONE\"}]}\n```\n", "docs/explanation/vision.md:2: no code table or fixture manifest defines the code DEMO_GONE"},
		{"prose after a nested fence", "README.md", "````markdown\n```\nIt\u2019s code.\n```\n````\n\nIt\u2019s prose.\n", "README.md:7: the prose holds \u2019 (U+2019)"},
		{"unknown code in a block that the file never closes", "README.md", "# Read me\n\n```json\n{\"errors\":[{\"code\":\"DEMO_OPEN\"}]}\n", "README.md:4: no code table or fixture manifest defines the code DEMO_OPEN"},
		{"code of a table in an example", "providers/demo/spec.md", "# Demo\n\n## Error codes\n\n| Code | Exit | When |\n|---|---|---|\n| `DEMO_BROKEN` | 1 | It broke |\n\nA provider writes its table so:\n\n```markdown\n## Error codes\n\n| Code | Exit | When |\n|---|---|---|\n| `DEMO_PHANTOM` | 1 | Example |\n```\n\nIt never answers the code `DEMO_PHANTOM`.\n", "providers/demo/spec.md:19: no code table or fixture manifest defines the code DEMO_PHANTOM"},
		{"unknown code in a warnings example over lines", "docs/explanation/vision.md", "```json\n{\n  \"ok\": true,\n  \"warnings\": [\n    {\"code\": \"DEMO_SLOW\"},\n    {\"code\": \"DEMO_FAST\"}\n  ]\n}\n```\n", "docs/explanation/vision.md:6: no code table or fixture manifest defines the code DEMO_FAST"},
		{"declared code without its manifest", "docs/notes.md", "It dispatches, with the own code `HELLO_GRUMPY`.\n", "docs/notes.md:1: no code table or fixture manifest defines the code HELLO_GRUMPY"},
		{"em dash in prose", "docs/notes.md", "It dispatches \u2014 fast.\n", "docs/notes.md:1: the prose holds \u2014 (U+2014)"},
		{"curly apostrophe in prose", "AGENTS.md", "# AGENTS.md\n\n## Code\n\nIt\u2019s fine.\n", "AGENTS.md:5: the prose holds \u2019 (U+2019)"},
		{"curly quotes in a table cell", "README.md", "| A | B |\n|---|---|\n| x | \u201cy\u201d |\n", "README.md:3: the prose holds \u201c (U+201C)"},
		{"left single quote in prose", "README.md", "A \u2018word\u2019.\n", "README.md:1: the prose holds \u2018 (U+2018)"},
		{"right double quote in prose", "README.md", "A word\u201d.\n", "README.md:1: the prose holds \u201d (U+201D)"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := repository(t)
			sources(t, root)
			if tc.name == "declared code without its manifest" {
				if err := os.Remove(filepath.Join(root, "testdata", "providers", "hello", "manifest.toml")); err != nil {
					t.Fatal(err)
				}
			}
			write(t, filepath.Join(root, "AGENTS.md"), "# AGENTS.md\n\n## Code\n")
			write(t, filepath.Join(root, filepath.FromSlash(tc.file)), tc.text)
			var out strings.Builder
			if err := run([]string{"check", root}, &out); err == nil {
				t.Fatalf("check passed:\n%s", tc.text)
			}
			if !strings.Contains(out.String(), tc.want) {
				t.Errorf("check lacks %q:\n%s", tc.want, out.String())
			}
		})
	}
}

func TestCheckCodesAndTypographyPass(t *testing.T) {
	known := "It answers the code `USAGE_INVALID`, the error code `DEMO_BROKEN`, the warning code `DEMO_SLOW`, the warning code `CONFIG_UNKNOWN_KEY`, and, as an example, the code `FLEET_HOST_DOWN`.\n"
	outside := "Set `NCLY_JSON` and `NCLY_LANG`, exit code `78` or `2`, and expect `SOME_THING`, OTHER_THING, the codes `NONE_SUCH`, and code: `NOPE_NOPE`.\n\n" +
		"| Code | Meaning |\n|---|---|\n| `0` | Success |\n| `130` | Ctrl-C |\n\n" +
		"```json\n{\"ok\":false,\"errors\":[{\"code\":\"USAGE_INVALID\",\"message\":\"m\"}],\"warnings\":[{\"code\":\"DEMO_SLOW\"}]}\n{\"checks\":[{\"id\":\"x\",\"code\":\"NOT_IN_AN_ENVELOPE\"}]}\n```\n\n" +
		"```\nstderr '\"code\":\"NOT_IN_AN_ENVELOPE\"'\n```\n"
	typography := "Write `a \u2014 b` and `\u2018x\u2019`.\n\n```\nIt\u2019s \u201cquoted\u201d \u2014 here.\n```\n\n- A list\n\n  ~~~\n  \u2014 in an indented block\n  ~~~\n"
	nested := "````markdown\n```\nIt\u2019s \u2014 code.\n```\n````\n\n" +
		"```json\n{\"errors\":[{\"message\":\"[\",\"code\":\"USAGE_INVALID\"}],\"checks\":[{\"code\":\"OUT_OF_SCOPE\"}]}\n```\n"
	root := repository(t)
	sources(t, root)
	write(t, filepath.Join(root, "testdata", "providers", "hello", "manifest.toml"), "domain = \"hello\"\n\n[[errors]] # the own codes\ncode = 'HELLO_GRUMPY'\nexit = 1\n")
	write(t, filepath.Join(root, "AGENTS.md"), "# AGENTS.md\n\n## Code\n")
	write(t, filepath.Join(root, "docs", "explanation", "vision.md"), known+"\n"+outside+"\n"+typography+"\n"+nested+"Own code `HELLO_GRUMPY`.\n")
	write(t, filepath.Join(root, "docs", "archived", "chat.md"), "The code `GONE_CODE` \u2014 it\u2019s old.\n")
	write(t, filepath.Join(root, "providers", "demo", "testdata", "notes.md"), "The code `FIXTURE_ONLY` \u2014 here.\n")
	var out strings.Builder
	if err := run([]string{"check", root}, &out); err != nil {
		t.Fatalf("%v\n%s", err, out.String())
	}
}
