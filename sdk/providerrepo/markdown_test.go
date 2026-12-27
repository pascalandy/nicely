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

func TestHiddenInstall(t *testing.T) {
	const example = "## Install\n\n<!--\n~~~sh\nhidden\n~~~\n-->\n"
	if got, err := releaseInstallBlock([]byte(example)); err == nil {
		t.Fatalf("accepted hidden script %q", got)
	}
	if got, err := releaseInstallBlock([]byte(example + "\n~~~sh\nvisible\n~~~")); err != nil || got != "visible" {
		t.Fatal(got, err)
	}
}

func TestEscapedAcceptance(t *testing.T) {
	const spec = "## Limits\n| ID | State | Limit | Accepted |\n|---|---|---|---|\n| `demo` | limit | desc; Output: path \\| claimed |"
	row := SpecLines(spec)[3]
	if len(row.Cells) != 3 {
		t.Fatal(row.Cells)
	}
	if problems, _ := specProblems(spec); len(problems) == 0 {
		t.Fatal("accepted a missing cell")
	}
}

func TestInstallScope(t *testing.T) {
	for _, example := range []string{"##\n~~~sh\nwrong\n~~~", "> ~~~sh\n> wrong\n> ~~~", "- ~~~sh\n  wrong\n  ~~~"} {
		if got, err := releaseInstallBlock([]byte("## Install\n\n" + example)); err == nil {
			t.Errorf("accepted %q", got)
		}
	}
}

func TestInstallParsedScript(t *testing.T) {
	const readme = "## Install\n\n  ~~~sh\n  cat <<EOF\n  value\n  EOF\n  echo after\n  ~~~\n"
	got, err := releaseInstallBlock([]byte(readme))
	if err != nil || got != "cat <<EOF\nvalue\nEOF\necho after" {
		t.Fatal(got, err)
	}
}

func TestCommentedAcceptance(t *testing.T) {
	const table = "| ID | State | Limit | Accepted |\n|---|---|---|---|\n| `demo` | limit | desc; Output: path | by owner |\n"
	if err := SpecCheckOutputLimit("## Limits\n\n<!--\n"+table+"-->\n", "demo", "path"); err == nil {
		t.Fatal("comment supplied acceptance")
	}
	if err := SpecCheckOutputLimit("## Limits\n\n"+table, "demo", "path"); err != nil {
		t.Fatal(err)
	}
}
