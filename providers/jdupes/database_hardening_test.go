package jdupes

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
)

func seedDB() (string, string) {
	line := "2," + strings.Repeat("0000000000000001,", 5)
	seed := "jdupes hashdb:2,0,1234\n" + line + "tree/gone\n"
	fresh := "jdupes hashdb:2,0,2345\n" + line + "tree/a\n" + line + "tree/b\n"
	return seed, fresh
}

func TestMalformedAndUnexpectedStderrOnExitZero(t *testing.T) {
	fixture(t)
	seed, fresh := seedDB()
	file(t, "prior.db", seed)

	cases := []struct {
		name   string
		verb   string
		args   []string
		force  bool
		script string
	}{
		{"find truncated", "find", []string{"tree"}, false, `printf 'tree/a\0tree/b'`},
		{"find stderr", "find", []string{"tree"}, false, `echo 'warning: odd' >&2; echo 'No duplicates found.'`},
		{"unique truncated", "unique", []string{"tree"}, false, `printf 'tree/a'`},
		{"unique wrong fallback", "unique", []string{"tree"}, false, `echo 'No duplicates found.'`},
		{"unique stderr", "unique", []string{"tree"}, false, `echo 'warning: odd' >&2; printf 'tree/a\0\n'`},
		{"dedupe truncated", "dedupe", []string{"tree"}, true, `if [ "$2" = "-B" ]; then printf '  [SRC] tree/a\n'; else ` + matches + `; fi`},
		{"dedupe stderr", "dedupe", []string{"tree"}, true, `if [ "$2" = "-B" ]; then echo 'warn' >&2; printf '  [SRC] tree/a\n  ====> tree/b\n\n'; else ` + matches + `; fi`},
		{"index stderr", "index", []string{"tree", "idx.db"}, false, "echo 'warning: odd' >&2\nprintf '%s' '" + fresh + "' > \"$4\""},
		{"clean stderr", "clean", []string{"tree", "prior.db", "cln.db"}, false, "echo 'notice: hashdb is experimental.\nwarning: odd' >&2\nprintf '%s' '" + fresh + "' > \"$4\""},
		{"backup stderr", "backup", []string{"tree", "prior.db", "bak.db"}, false, "echo 'warning: odd' >&2\nprintf '%s' '" + fresh + "' > \"$4\""},
	}
	for _, tc := range cases {
		fake(t, tc.script)
		call := invocation(t, tc.verb, tc.args...)
		if tc.force {
			call.Flags["force"] = "true"
		}
		var stdout bytes.Buffer
		call.Stdout = &stdout
		out := handle(t.Context(), call)
		if got := registry(t).Decide(out); got.Lead != contract.Runtime || got.Exit != 1 {
			t.Fatalf("%s: got %+v", tc.name, got)
		}
		if stdout.Len() != 0 {
			t.Fatalf("%s: leaked stdout %q", tc.name, stdout.String())
		}
	}
	for _, path := range []string{"idx.db", "cln.db", "bak.db", "bak.db.bak"} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatalf("unexpected published file %s", path)
		}
	}
}

func TestDatabaseEmptyStderrSucceeds(t *testing.T) {
	fixture(t)
	seed, fresh := seedDB()
	file(t, "prior.db", seed)
	fake(t, "printf '%s' '"+fresh+"' > \"$4\"")

	for _, tc := range []struct {
		verb string
		args []string
	}{
		{"index", []string{"tree", "idx.db"}},
		{"clean", []string{"tree", "prior.db", "cln.db"}},
		{"backup", []string{"tree", "prior.db", "bak.db"}},
	} {
		// Dry-run plain text stdout must be non-empty.
		dry := invocation(t, tc.verb, tc.args...)
		dry.Flags["dry-run"] = "true"
		var dryOut bytes.Buffer
		dry.Stdout = &dryOut
		if out := handle(t.Context(), dry); len(out.Errors) != 0 || strings.TrimSpace(dryOut.String()) == "" {
			t.Fatalf("%s dry-run failed: %+v out=%q", tc.verb, out.Errors, dryOut.String())
		}

		// Real run with empty stderr must succeed and write non-empty plain text.
		call := invocation(t, tc.verb, tc.args...)
		var stdout bytes.Buffer
		call.Stdout = &stdout
		out := handle(t.Context(), call)
		if len(out.Errors) != 0 || strings.TrimSpace(stdout.String()) == "" {
			t.Fatalf("%s empty stderr failed: %+v out=%q", tc.verb, out.Errors, stdout.String())
		}
	}
}

func TestBackupDryRunRefusalSilentAndCompetingBak(t *testing.T) {
	fixture(t)
	seed, fresh := seedDB()
	file(t, "prior.db", seed)
	file(t, "out.db.bak", "existing-bak")
	fake(t, "exit 1")

	// When out.db is absent but out.db.bak exists, backup --dry-run must refuse with empty stdout.
	for _, jsonMode := range []bool{false, true} {
		call := invocation(t, "backup", "tree", "prior.db", "out.db")
		call.Flags["dry-run"] = "true"
		call.JSON = jsonMode
		var stdout bytes.Buffer
		call.Stdout = &stdout
		out := handle(t.Context(), call)
		if got := registry(t).Decide(out); got.Lead != contract.ConfirmationRequired || got.Exit != contract.ExitUsage {
			t.Fatalf("backup dry-run json=%t: got %+v", jsonMode, got)
		}
		if !strings.Contains(out.Errors[0].Message, "out.db.bak") {
			t.Fatalf("backup dry-run json=%t: message did not name backup path: %+v", jsonMode, out.Errors[0])
		}
		if stdout.Len() != 0 {
			t.Fatalf("backup dry-run json=%t: leaked stdout %q", jsonMode, stdout.String())
		}
	}

	// Competing writer creating race.db.bak during Publish must report race.db.bak.
	fake(t, "printf '%s' '"+fresh+"' > \"$4\"\nprintf 'competing' > race.db.bak")
	call := invocation(t, "backup", "tree", "prior.db", "race.db")
	var stdout bytes.Buffer
	call.Stdout = &stdout
	out := handle(t.Context(), call)
	if got := registry(t).Decide(out); got.Lead != contract.ConfirmationRequired || got.Exit != contract.ExitUsage {
		t.Fatalf("competing bak: got %+v", got)
	}
	if !strings.Contains(out.Errors[0].Message, "race.db.bak") {
		t.Fatalf("competing bak message must name race.db.bak, got %q", out.Errors[0].Message)
	}
	if stdout.Len() != 0 {
		t.Fatalf("competing bak leaked stdout %q", stdout.String())
	}
	if data, err := os.ReadFile("race.db.bak"); err != nil || string(data) != "competing" {
		t.Fatalf("competing bak lost: %v %q", err, string(data))
	}
	if _, err := os.Stat("race.db"); !os.IsNotExist(err) {
		t.Fatal("race.db published after backup conflict")
	}
}

func TestForceReplaceConflictReturnsRuntime(t *testing.T) {
	fixture(t)
	_, fresh := seedDB()
	file(t, "target.db", "original")
	fake(t, "printf '%s' '"+fresh+"' > \"$4\"\nprintf 'changed-by-other' > target.db")
	call := invocation(t, "index", "tree", "target.db")
	call.Flags["force"] = "true"
	var stdout bytes.Buffer
	call.Stdout = &stdout
	out := handle(t.Context(), call)
	if got := registry(t).Decide(out); got.Lead != contract.Runtime || got.Exit != 1 {
		t.Fatalf("force conflict: got %+v", got)
	}
	if stdout.Len() != 0 {
		t.Fatalf("force conflict leaked stdout %q", stdout.String())
	}
	if data, err := os.ReadFile("target.db"); err != nil || string(data) != "changed-by-other" {
		t.Fatalf("competing write overwritten: %v %q", err, string(data))
	}
}

func TestUniqueEmptyAndFilteredEmpty(t *testing.T) {
	fixture(t)
	for _, dir := range []string{"empty", "zero", "mixed", "upper", "combo"} {
		if err := os.Mkdir(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	file(t, "zero/empty.txt", "")
	file(t, "mixed/c.txt", "hi")
	file(t, "upper/C.TXT", "hi")
	file(t, "combo/big.bin", "123456")
	file(t, "combo/small.txt", "1")
	fake(t, "echo 'No duplicates found.'")

	for _, tc := range []struct {
		name  string
		dir   string
		flags map[string]string
	}{
		{"empty dir", "empty", nil},
		{"only zero-byte file", "zero", nil},
		{"filtered by min-size", "tree", map[string]string{"min-size": "99999"}},
		{"filtered by extension", "mixed", map[string]string{"extension": "zzz"}},
		{"filtered by min-size and extension", "combo", map[string]string{"min-size": "5", "extension": "txt"}},
	} {
		call := invocation(t, "unique", tc.dir)
		for k, v := range tc.flags {
			call.Flags[k] = v
		}
		var stdout bytes.Buffer
		call.Stdout = &stdout
		out := handle(t.Context(), call)
		if len(out.Errors) != 0 {
			t.Fatalf("%s: unexpected errors %+v", tc.name, out.Errors)
		}
		data := out.Data.(fields)
		paths, ok := data["paths"].([]string)
		if !ok || len(paths) != 0 || data["count"] != 0 {
			t.Fatalf("%s: unexpected result %+v", tc.name, data)
		}
		if !strings.Contains(stdout.String(), "Unique files: 0") {
			t.Fatalf("%s: unexpected stdout %q", tc.name, stdout.String())
		}
	}

	// Any eligible file remaining must reject "No duplicates found." as RUNTIME in plain and JSON modes.
	for _, tc := range []struct {
		name  string
		dir   string
		flags map[string]string
	}{
		{"no options", "tree", nil},
		{"min-size eligible", "tree", map[string]string{"min-size": "1"}},
		{"extension txt vs c.txt", "mixed", map[string]string{"extension": "txt"}},
		{"extension TXT vs c.txt", "mixed", map[string]string{"extension": "TXT"}},
		{"extension txt vs C.TXT", "upper", map[string]string{"extension": "txt"}},
		{"extension TXT vs C.TXT", "upper", map[string]string{"extension": "TXT"}},
		{"one-file-system eligible", "tree", map[string]string{"one-file-system": "true"}},
	} {
		for _, jsonMode := range []bool{false, true} {
			call := invocation(t, "unique", tc.dir)
			call.JSON = jsonMode
			for k, v := range tc.flags {
				call.Flags[k] = v
			}
			var stdout bytes.Buffer
			call.Stdout = &stdout
			out := handle(t.Context(), call)
			if got := registry(t).Decide(out); got.Lead != contract.Runtime || got.Exit != 1 {
				t.Fatalf("%s json=%t: got %+v", tc.name, jsonMode, got)
			}
			if stdout.Len() != 0 {
				t.Fatalf("%s json=%t: leaked stdout %q", tc.name, jsonMode, stdout.String())
			}
		}
	}
}
