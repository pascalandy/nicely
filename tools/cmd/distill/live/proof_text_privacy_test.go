package live

import (
	"strings"
	"testing"
)

func TestS1DynamicKeySanitized(t *testing.T) {
	const privateKey = "PRIVATE_TEST_STRING"
	script := "#!/bin/sh\necho '{\"ok\":true,\"contract_version\":1,\"pages\":2,\"tags\":{\"" + privateKey + "\":\"bad\"}}'\n"
	a := Assertion{
		Job:      "inspect",
		ID:       "secret-key",
		Args:     []string{"inspect", "--json"},
		Expected: Outcome{Fields: map[string]any{"pages": float64(2)}},
	}
	raw, runErr, _, evErr := runDemoHarness(t, script, a)
	if runErr == nil || evErr == nil {
		t.Fatalf("expected additionalProperties failure, got runErr=%v evErr=%v", runErr, evErr)
	}
	if !strings.Contains(evErr.Error(), "inspect/secret-key [answer_schema]:") || !strings.Contains(evErr.Error(), "additionalProperties") {
		t.Fatalf("missing schema keyword metadata in %q", evErr.Error())
	}
	if strings.Contains(string(raw), privateKey) || strings.Contains(evErr.Error(), privateKey) {
		t.Fatalf("dynamic key leaked in schema failure: raw=%s err=%v", raw, evErr)
	}
}

func TestS3TextDryRunPlainPass(t *testing.T) {
	t.Run("plain-pass", func(t *testing.T) {
		script := "#!/bin/sh\nprintf 'would print\\n'\n"
		a := Assertion{Job: "txt", ID: "dry", Args: []string{"text", "--dry-run", "--json"}, Expected: Outcome{Files: map[string]File{"out.txt": {Exists: false}}}}
		raw, runErr, obs, evErr := runDemoHarness(t, script, a)
		if runErr != nil || evErr != nil {
			t.Fatalf("unexpected failure: runErr=%v evErr=%v raw=%s", runErr, evErr, raw)
		}
		if cause := mismatchCause(a, obs["TestDistill/case"][0], ""); cause != "" {
			t.Fatalf("unexpected mismatch cause: %s", cause)
		}
	})
	t.Run("rejects-fields", func(t *testing.T) {
		script := "#!/bin/sh\nprintf 'would print\\n'\n"
		a := Assertion{Job: "txt", ID: "dry-fields", Args: []string{"text", "--dry-run", "--json"}, Expected: Outcome{Fields: map[string]any{"dry_run": true}}}
		raw, runErr, _, evErr := runDemoHarness(t, script, a)
		if runErr == nil || evErr == nil || !strings.Contains(evErr.Error(), "txt/dry-fields [preflight]:") {
			t.Fatalf("want preflight error, got runErr=%v evErr=%v raw=%s", runErr, evErr, raw)
		}
	})
}
