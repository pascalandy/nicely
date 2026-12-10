package client

import (
	"os"
	"testing"
)

func TestJSONWriteStagesPrivateFileAndKeepsDestinationOnScrubFailure(t *testing.T) {
	dir := t.TempDir()
	input := stubFixture(t, dir, "input.pdf", "")
	output := stubFixture(t, dir, "output.json", "previous output")
	t.Setenv("QPDF_TEST_OUTPUT", output)
	const script = `#!/bin/sh
for arg; do path="$arg"; done
[ "$path" != "$QPDF_TEST_OUTPUT" ] || exit 70
case "$(/bin/ls -ld "$path")" in
-rw-------*) ;;
*) exit 71 ;;
esac
printf '{"encrypt":' > "$path"
`
	useQPDFStub(t, dir, script)
	_, err := NewDirect().JSONWrite(t.Context(), JSONWriteReq{Input: input, Output: output, Keys: []string{"encrypt"}})
	assertMalformed(t, err, "JSON output")
	got, err := os.ReadFile(output)
	if err != nil || string(got) != "previous output" {
		t.Fatalf("destination changed: %q, %v", got, err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 3 {
		t.Fatalf("expected only stub, input, and destination, got %v, %v", entries, err)
	}
}
