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
