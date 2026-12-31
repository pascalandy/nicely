package jdupes

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
)

func TestInvalidHashDBInputRejected(t *testing.T) {
	fixture(t)
	fake(t, "exit 99")
	line := "2," + strings.Repeat("0000000000000001,", 5)
	badInputs := []struct {
		name string
		body string
	}{
		{"empty path", ""},
		{"alg 999", "jdupes hashdb:2,999,1234\n" + line + "tree/a\n"},
		{"alg 1", "jdupes hashdb:2,1,1234\n" + line + "tree/a\n"},
		{"alg 2", "jdupes hashdb:2,2,1234\n" + line + "tree/a\n"},
		{"alg 00", "jdupes hashdb:2,00,1234\n" + line + "tree/a\n"},
		{"alg negative", "jdupes hashdb:2,-1,1234\n" + line + "tree/a\n"},
		{"alg non-numeric", "jdupes hashdb:2,abc,1234\n" + line + "tree/a\n"},
		{"malformed record", "jdupes hashdb:2,0,1234\n2,deadbeef,tree/a\n"},
	}
	for _, input := range badInputs {
		path := ""
		if input.body != "" {
			path = "bad.db"
			file(t, path, input.body)
		}
		for _, jsonMode := range []bool{false, true} {
			for _, verb := range []string{"clean", "backup"} {
				for _, dry := range []bool{true, false} {
					call := invocation(t, verb, "tree", path, "out.db")
					call.JSON = jsonMode
					if dry {
						call.Flags["dry-run"] = "true"
					}
					var stdout bytes.Buffer
					call.Stdout = &stdout
					out := handle(t.Context(), call)
					if got := registry(t).Decide(out); got.Lead != contract.UsageInvalid || got.Exit != contract.ExitUsage {
						t.Fatalf("%s %s dry=%t json=%t: got %+v", input.name, verb, dry, jsonMode, got)
					}
					if stdout.Len() != 0 {
						t.Fatalf("%s %s dry=%t json=%t: leaked stdout %q", input.name, verb, dry, jsonMode, stdout.String())
					}
				}
			}
			for _, verb := range []string{"find", "summary", "report", "check", "unique"} {
				call := invocation(t, verb, "tree")
				call.Flags["database"] = path
				call.JSON = jsonMode
				var stdout bytes.Buffer
				call.Stdout = &stdout
				out := handle(t.Context(), call)
				if got := registry(t).Decide(out); got.Lead != contract.UsageInvalid || got.Exit != contract.ExitUsage {
					t.Fatalf("%s %s --database json=%t: got %+v", input.name, verb, jsonMode, got)
				}
				if stdout.Len() != 0 {
					t.Fatalf("%s %s --database json=%t: leaked stdout %q", input.name, verb, jsonMode, stdout.String())
				}
			}
		}
	}
	for _, path := range []string{"out.db", "out.db.bak"} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatalf("unexpected published file %s", path)
		}
	}
}
