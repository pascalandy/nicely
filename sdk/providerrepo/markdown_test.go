package providerrepo

import "testing"

func TestMarkdownIntake(t *testing.T) {
	const before = "~~~\n## Intake\n~~~\n"
	const after = "## Next\r\n"
	got, ok := withIntake(before+"## Intake\r\nold\n"+after, "new\n")
	if !ok || got != before+"new\n\n"+after {
		t.Fatal(got)
	}
}

func TestMarkdownInstall(t *testing.T) {
	got, err := releaseInstallBlock([]byte("~~~~\n## Install\n```sh\nbad\n```\n~~~~\n## Install\r\n~~~sh\r\n## comment\r\nok\r\n~~~"))
	if err != nil || got != "## comment\nok" {
		t.Fatal(got, err)
	}
	if _, err := releaseInstallBlock([]byte("## Install\n~~~sh\nincomplete")); err == nil {
		t.Fatal("unclosed script")
	}
}

func TestMarkdownSpec(t *testing.T) {
	lines := SpecLines("## Limits\n~~~\n## Other\n| `fake` |\n~~~\n| `real` |")
	if lines[3].ID != "" || lines[5].ID != "real" || lines[5].Part != "Limits" {
		t.Fatal(lines)
	}
}

func TestMarkdownRules(t *testing.T) {
	const table = "| Enforced by |\n|---|\n| Prose only |\n"
	if n, p, _ := countRules("~~~\n" + table + "~~~\n" + table); n != 1 || p != 1 {
		t.Fatal(n, p)
	}
}
