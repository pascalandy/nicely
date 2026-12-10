package qpdf

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

// TestProtocol guards qpdf output drift, unmapped exits, and status-exit ambiguity offline.
func TestProtocol(t *testing.T) {
	dir := t.TempDir()
	binary := filepath.Join(dir, "ncly-qpdf")
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	build := exec.CommandContext(ctx, "go", "build", "-o", binary, "./cmd/ncly-qpdf")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build: %v %s", err, out)
	}
	fake := `#!/bin/sh
if [ "$1" = "--version" ]; then printf 'qpdf version 12.4.2\n'; exit 0; fi
printf '%s' "$QPDF_TEST_OUTPUT"
if [ "$QPDF_TEST_SCHEMA" = true ]; then
    present=false
    while IFS= read -r arg; do
        if [ "$arg" = --test-json-schema ]; then present=true; fi
    done < "${1#@}"
    if [ "$present" = false ]; then exit 0; fi
fi
printf '%s' "$QPDF_TEST_ERROR" >&2
exit "$QPDF_TEST_EXIT"
`
	if err := os.WriteFile(filepath.Join(dir, "qpdf"), []byte(fake), 0o700); err != nil {
		t.Fatal(err)
	}
	input := filepath.Join(dir, "input.pdf")
	if err := os.WriteFile(input, []byte("fixture"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, row := range []struct {
		name, verb, output, stderr, code string
		exit, want                       int
		schema                           bool
	}{
		{"count-drift", "count", "not a count\n", "", "RUNTIME", 0, 1, false},
		{"json-drift", "inspect", "{}", "", "RUNTIME", 0, 1, false},
		{"null-attachment-stream", "inspect", `{"version":2,"parameters":{"decodelevel":"generalized"},"attachments":{"fixture":{"filespec":"1 0 R","streams":{"/F":null}}},"qpdf":[{}, {"obj:1 0 R":{"value":{"/EF":{"/F":"2 0 R"}}},"obj:2 0 R":{"stream":{"dict":{}}}}]}`, "", "RUNTIME", 0, 1, false},
		{"schema-failed-zero-exit", "inspect", `{"version":2,"parameters":{"decodelevel":"generalized"}}`, "QPDFJob didn't create JSON that complies with its own rules.\n", "QPDF_FAILED", 0, 1, true},
		{"unknown-exit", "count", "", "", "RUNTIME", 79, 1, false},
		{"status-error", "encrypted", "", "qpdf: damaged input", "QPDF_FAILED", 2, 1, false},
	} {
		t.Run(row.name, func(t *testing.T) {
			args := []string{"pdf", row.verb, "--input", input, "--json"}
			if row.schema {
				args = append(args, "--validate-schema")
			}
			cmd := exec.CommandContext(ctx, binary, args...)
			cmd.Env = append(os.Environ(), "HOME="+dir, "XDG_CONFIG_HOME="+dir, "XDG_DATA_HOME="+dir, "XDG_STATE_HOME="+dir, "NCLY_CONFIG=", "PATH="+dir, "NCLY_NO_INPUT=1", "NCLY_JSON=1", "QPDF_TEST_OUTPUT="+row.output, "QPDF_TEST_ERROR="+row.stderr, "QPDF_TEST_EXIT="+strconv.Itoa(row.exit), "QPDF_TEST_SCHEMA="+strconv.FormatBool(row.schema))
			var stdout, stderr bytes.Buffer
			cmd.Stdout = &stdout
			cmd.Stderr = &stderr
			err := cmd.Run()
			var ended *exec.ExitError
			if !errors.As(err, &ended) || ended.ExitCode() != row.want || stdout.Len() != 0 {
				t.Fatalf("wrong failure: %v %s %s", err, stdout.Bytes(), stderr.Bytes())
			}
			lines := bytes.Split(bytes.TrimSpace(stderr.Bytes()), []byte("\n"))
			var answer struct {
				Errors []struct {
					Code string `json:"code"`
				} `json:"errors"`
			}
			if json.Unmarshal(lines[len(lines)-1], &answer) != nil || len(answer.Errors) != 1 || answer.Errors[0].Code != row.code {
				t.Fatalf("wrong code: %s", stderr.Bytes())
			}
		})
	}
}
