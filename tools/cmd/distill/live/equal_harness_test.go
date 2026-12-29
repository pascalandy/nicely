package live

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestHarnessEqualAndFileSHA256(t *testing.T) {
	inspectScript := `#!/bin/sh
echo '{"ok":true,"contract_version":1,"pages":2,"meta":{"a":1,"b":2},"items":[1,2],"big":9007199254740993}'
`
	t.Run("equal-pass-reordered-object", func(t *testing.T) {
		a := Assertion{
			Job:  "inspect",
			ID:   "eq-ok",
			Args: []string{"inspect", "--json"},
			Equal: map[string]json.RawMessage{
				"meta":  json.RawMessage(`{"b": 2, "a": 1}`),
				"items": json.RawMessage(`[1, 2]`),
				"big":   json.RawMessage(`9007199254740993`),
			},
		}
		_, runErr, obs, evErr := runDemoHarness(t, inspectScript, a)
		must(t, runErr)
		must(t, evErr)
		got := obs["TestDistill/case"][0]
		wantDigest, err := equalDigest(a.Equal)
		must(t, err)
		if !got.EqualMatched || got.EqualDigest != wantDigest {
			t.Fatalf("got matched=%v digest=%q, want true %q", got.EqualMatched, got.EqualDigest, wantDigest)
		}
	})
	t.Run("equal-fail-array-order", func(t *testing.T) {
		a := Assertion{
			Job:   "inspect",
			ID:    "eq-order",
			Args:  []string{"inspect", "--json"},
			Equal: map[string]json.RawMessage{"items": json.RawMessage(`[2, 1]`)},
		}
		_, runErr, obs, evErr := runDemoHarness(t, inspectScript, a)
		must(t, runErr)
		must(t, evErr)
		got := obs["TestDistill/case"][0]
		wantDigest, err := equalDigest(a.Equal)
		must(t, err)
		if got.EqualMatched || got.EqualDigest != wantDigest {
			t.Fatalf("wrong array order must fail: matched=%v digest=%q", got.EqualMatched, got.EqualDigest)
		}
		cause := mismatchCause(a, got, wantDigest)
		if !strings.Contains(cause, "equal mismatch") || !strings.Contains(cause, wantDigest) {
			t.Fatalf("unexpected cause: %q", cause)
		}
	})
	t.Run("equal-fail-big-int", func(t *testing.T) {
		a := Assertion{
			Job:   "inspect",
			ID:    "eq-big",
			Args:  []string{"inspect", "--json"},
			Equal: map[string]json.RawMessage{"big": json.RawMessage(`9007199254740992`)},
		}
		_, runErr, obs, evErr := runDemoHarness(t, inspectScript, a)
		must(t, runErr)
		must(t, evErr)
		if obs["TestDistill/case"][0].EqualMatched {
			t.Fatal("big integer mismatch must fail")
		}
	})
	t.Run("file-sha256", func(t *testing.T) {
		const payload = "exact-file-bytes-for-sha256"
		wantSum := hash([]byte(payload))
		script := "#!/bin/sh\nprintf '" + payload + "' > out.pdf\necho '{\"ok\":true,\"contract_version\":1,\"output\":\"out.pdf\"}'\n"
		a := Assertion{
			Job:      "write",
			ID:       "sha-ok",
			Args:     []string{"write", "out.pdf", "--json"},
			Expected: Outcome{Files: map[string]File{"out.pdf": {Exists: true, SHA256: wantSum}}},
		}
		_, runErr, obs, evErr := runDemoHarness(t, script, a)
		must(t, runErr)
		must(t, evErr)
		got := obs["TestDistill/case"][0]
		if got.Observed.Files["out.pdf"].SHA256 != wantSum {
			t.Fatalf("got SHA256 %q, want %q", got.Observed.Files["out.pdf"].SHA256, wantSum)
		}
		bad := a
		bad.Expected.Files = map[string]File{"out.pdf": {Exists: true, SHA256: strings.Repeat("0", 64)}}
		if cause := mismatchCause(bad, got, ""); !strings.Contains(cause, "file out.pdf SHA256=") {
			t.Fatalf("unexpected SHA256 mismatch cause: %q", cause)
		}
	})
}
