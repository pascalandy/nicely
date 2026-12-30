package languagetool

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

func TestExitZeroAdversarial(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.Mkdir("texts", 0o700); err != nil {
		t.Fatal(err)
	}
	writeSample(t, "note.txt", "This is is a test.\n")
	writeSample(t, "pair.txt", "Das ist.\tThis is.\n")
	writeSample(t, "texts/note.txt", "This is is a test.\n")
	runtimeVerdict := contract.Verdict{Lead: contract.Runtime, Exit: contract.ExitRuntime}
	usageVerdict := contract.Verdict{Lead: contract.UsageInvalid, Exit: contract.ExitUsage}

	for _, tc := range []struct {
		name, mode, path, body string
		want                   contract.Verdict
	}{
		{"bitext-truncated", "bitext", "pair.txt", `echo '1.) Line 1, column 2, Rule ID: ABC'`, runtimeVerdict},
		{"bitext-embedded-time", "bitext", "pair.txt", `echo 'User text Time: tomorrow'`, runtimeVerdict},
		{"bitext-trailing-after-time", "bitext", "pair.txt", "printf '%s\\ntrailing\\n' '" + ltTime + "'", runtimeVerdict},
		{"tree-truncated", "tree", "texts", `echo '1.) Line 1, column 2, Rule ID: ABC'`, runtimeVerdict},
		{"tree-embedded-time", "tree", "texts", `echo 'User text Time: tomorrow'`, runtimeVerdict},
		{"tree-trailing-after-time", "tree", "texts", "printf '%s\\ntrailing\\n' '" + ltTime + "'", runtimeVerdict},
		{"analyze-truncated", "analyze", "note.txt", `echo '1.) Line 1, column 2, Rule ID: ABC'; printf '%s\n' '` + ltTrace + `' >&2`, runtimeVerdict},
		{"analyze-embedded-time", "analyze", "note.txt", `echo 'User text Time: tomorrow'; printf '%s\n' '` + ltTrace + `' >&2`, runtimeVerdict},
		{"analyze-trailing-after-time", "analyze", "note.txt", "printf '%s\\ntrailing\\n' '" + ltTime + "'; printf '%s\\n' '" + ltTrace + "' >&2", runtimeVerdict},
		{"analyze-missing-trace", "analyze", "note.txt", "echo '" + ltTime + "'; echo '5679 rules activated for language English (US)' >&2", runtimeVerdict},
		{"analyze-missing-footer", "analyze", "note.txt", "echo '" + ltTime + "'; echo '<S> This[DT]' >&2", runtimeVerdict},
		{"analyze-invalid-utf8-stderr", "analyze", "note.txt", "echo '" + ltTime + "'; printf '\\377\\n%s\\n' '" + ltTrace + "' >&2", runtimeVerdict},
		{"detect-truncated", "detect", "note.txt", `echo 'Using English for file note.txt' >&2; echo '1.) Line 1, column 2, Rule ID: ABC'`, runtimeVerdict},
		{"detect-embedded-time", "detect", "note.txt", `echo 'Using English for file note.txt' >&2; echo 'User text Time: tomorrow'`, runtimeVerdict},
		{"detect-trailing-after-time", "detect", "note.txt", "echo 'Using English for file note.txt' >&2; printf '%s\\ntrailing\\n' '" + ltTime + "'", runtimeVerdict},
		{"lines-garbage", "lines", "note.txt", `echo 'truncated output'`, runtimeVerdict},
		{"tags-empty-nonempty-input", "tags", "note.txt", `:`, runtimeVerdict},
		{"apply-empty-nonempty-input", "apply", "note.txt", `:`, runtimeVerdict},
		{"check-truncated-json", "check", "note.txt", `echo '{"language":{"code":"en"},"matches":['`, runtimeVerdict},
		{"check-missing-offset", "check", "note.txt", `echo '{"language":{"code":"en"},"matches":[{"length":1,"message":"x","rule":{"id":"R"},"replacements":[]}]}'`, runtimeVerdict},
		{"check-missing-length", "check", "note.txt", `echo '{"language":{"code":"en"},"matches":[{"offset":0,"message":"x","rule":{"id":"R"},"replacements":[]}]}'`, runtimeVerdict},
		{"check-null-offset", "check", "note.txt", `echo '{"language":{"code":"en"},"matches":[{"offset":null,"length":1,"message":"x","rule":{"id":"R"},"replacements":[]}]}'`, runtimeVerdict},
		{"check-null-length", "check", "note.txt", `echo '{"language":{"code":"en"},"matches":[{"offset":0,"length":null,"message":"x","rule":{"id":"R"},"replacements":[]}]}'`, runtimeVerdict},
		{"check-missing-rule", "check", "note.txt", `echo '{"language":{"code":"en"},"matches":[{"offset":0,"length":1,"message":"x","replacements":[]}]}'`, runtimeVerdict},
		{"check-missing-rule-id", "check", "note.txt", `echo '{"language":{"code":"en"},"matches":[{"offset":0,"length":1,"message":"x","rule":{},"replacements":[]}]}'`, runtimeVerdict},
		{"check-missing-message", "check", "note.txt", `echo '{"language":{"code":"en"},"matches":[{"offset":0,"length":1,"rule":{"id":"R"},"replacements":[]}]}'`, runtimeVerdict},
		{"check-null-replacements", "check", "note.txt", `echo '{"language":{"code":"en"},"matches":[{"offset":0,"length":1,"message":"x","rule":{"id":"R"},"replacements":null}]}'`, runtimeVerdict},
		{"check-empty-replacement-obj", "check", "note.txt", `echo '{"language":{"code":"en"},"matches":[{"offset":0,"length":1,"message":"x","rule":{"id":"R"},"replacements":[{}]}]}'`, runtimeVerdict},
		{"check-null-replacement-val", "check", "note.txt", `echo '{"language":{"code":"en"},"matches":[{"offset":0,"length":1,"message":"x","rule":{"id":"R"},"replacements":[{"value":null}]}]}'`, runtimeVerdict},
		{"languages-bad-line", "languages", "", `echo 'garbage'`, runtimeVerdict},
		{"profile-missing-rules", "profile", "note.txt", "echo '" + ltTime + "'", runtimeVerdict},
		{"profile-missing-table", "profile", "note.txt", `printf 'Analyze time: 1 ms\nTesting 4 rules\nTotal rule time: 1 ms\n'`, runtimeVerdict},
		{"profile-missing-footer", "profile", "note.txt", `printf 'Analyze time: 1 ms\nTesting 4 rules\nRule ID\n'`, runtimeVerdict},
		{"unknown-missing-summary", "unknown", "note.txt", "echo '" + ltTime + "'", runtimeVerdict},
		{"unknown-missing-time", "unknown", "note.txt", `echo 'Unknown words: [Zzqxx]'`, runtimeVerdict},
		{"unsupported-lang-exit0", "check", "note.txt", `echo "java.lang.IllegalArgumentException: 'zz' is not a language code known to LanguageTool" >&2; echo '{"language":{"code":"en"},"matches":[]}'`, usageVerdict},
		{"java-exception-exit0", "check", "note.txt", `echo 'java.lang.RuntimeException: boom' >&2; echo '{"language":{"code":"en"},"matches":[]}'`, runtimeVerdict},
		{"java-error-exit0", "languages", "", `echo 'java.lang.OutOfMemoryError: Java heap space' >&2; echo 'en English'`, runtimeVerdict},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fake(t, tc.body)
			call := provider.Call{Path: "languagetool " + tc.mode, Printer: testPrinter(t)}
			if tc.path != "" {
				call.Args = []string{tc.path}
			}
			refuse(t, call, tc.want)
		})
	}
}

func TestCheckEmptyReplacementValue(t *testing.T) {
	t.Chdir(t.TempDir())
	writeSample(t, "note.txt", "This is is a test.\n")
	fake(t, `echo '{"language":{"code":"en"},"matches":[{"offset":5,"length":5,"message":"Delete word","rule":{"id":"DEL"},"replacements":[{"value":""}]}]}'`)
	call := provider.Call{Path: "languagetool check", Args: []string{"note.txt"}, Printer: testPrinter(t), JSON: true}
	out := read(t.Context(), call)
	data, ok := out.Data.(map[string]any)
	if !ok || registry(t).Decide(out).Exit != contract.ExitOK || data["count"] != 1 {
		t.Fatalf("explicit empty replacement rejected: %+v", out)
	}
}

func TestAnalyzeTruncatedStderr(t *testing.T) {
	t.Chdir(t.TempDir())
	writeSample(t, "note.txt", "This is a test.\n")
	// Emit over 16_000_010 valid ASCII bytes on stderr using only POSIX shell builtins.
	fake(t, `echo '`+ltTime+`'
chunk='aaaaaaaaaaaaaaaa'
chunk="$chunk$chunk$chunk$chunk"
chunk="$chunk$chunk$chunk$chunk"
chunk="$chunk$chunk$chunk$chunk"
chunk="$chunk$chunk$chunk$chunk"
chunk="$chunk$chunk$chunk$chunk"
chunk="$chunk$chunk$chunk$chunk"
i=0
while [ "$i" -lt 245 ]; do
	printf '%s' "$chunk" >&2
	i=$((i + 1))
done
printf '\n<S> This[DT]\n5679 rules activated for language English (US)\n' >&2`)
	call := provider.Call{Path: "languagetool analyze", Args: []string{"note.txt"}, Printer: testPrinter(t)}
	refuse(t, call, contract.Verdict{Lead: contract.Runtime, Exit: contract.ExitRuntime})
}

func TestAnalyzeBenignExceptionText(t *testing.T) {
	t.Chdir(t.TempDir())
	writeSample(t, "exc.txt", "Exception in thread main.\n")
	fake(t, `echo '`+ltTime+`'
printf '%s\n' \
  'Expected text language: English (US)' \
  'Working on exc.txt...' \
  '<S> Exception[exception/NN] in[in/IN] thread[thread/NN] java.lang.RuntimeException: Error[error/NN].[./.]' \
  '5679 rules activated for language English (US)' >&2`)
	call := provider.Call{Path: "languagetool analyze", Args: []string{"exc.txt"}, Printer: testPrinter(t)}
	for _, call.JSON = range []bool{false, true} {
		var buf bytes.Buffer
		call.Stdout = &buf
		out := read(t.Context(), call)
		data, ok := out.Data.(map[string]any)
		if !ok || registry(t).Decide(out).Exit != contract.ExitOK || data["count"] != 0 {
			t.Fatalf("json=%v: %+v", call.JSON, out)
		}
		if call.JSON && buf.Len() != 0 {
			t.Fatalf("json stdout not silent: %q", buf.String())
		}
		if !call.JSON && !strings.Contains(buf.String(), "<S> Exception[exception/NN]") {
			t.Fatalf("human stdout missing trace: %q", buf.String())
		}
	}
}
