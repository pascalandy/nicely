package keepassxc

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestOutputUmask077(t *testing.T) {
	old := syscall.Umask(0o077)
	defer syscall.Umask(old)

	t.Run("os-writefile-export", func(t *testing.T) {
		c, r := fixture(t)
		dir := filepath.Dir(c.Args[0])
		src := writeValidDB(t, filepath.Join(dir, "input.kdbx"))
		if err := os.Chmod(src, 0o644); err != nil {
			t.Fatal(err)
		}
		out := filepath.Join(dir, "out.csv")
		c.Path = "keepassxc export-csv"
		c.Args = []string{src, out}
		fake(t, `if [ "$3" = xml ]; then printf '%s\n' '<KeePassFile><Root><Group><UUID>root</UUID><Entry><UUID>e</UUID><String><Key>Title</Key><Value>Test</Value></String></Entry></Group></Root></KeePassFile>'; else printf 'Group,Title,Username,Password,URL,Notes,TOTP,Icon,Modified,Created\n,Test,,,,,,,,\n'; fi`)
		if got := r.Decide(handle(t.Context(), c)); got.Exit != 0 {
			t.Fatal(got)
		}
		info, err := os.Stat(out)
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm()&0o077 != 0 {
			t.Fatalf("export mode %o leaks group or other bits", info.Mode().Perm())
		}
	})

	t.Run("wrapped-program-output", func(t *testing.T) {
		c, r := fixture(t)
		dir := filepath.Dir(c.Args[0])
		src := writeValidDB(t, filepath.Join(dir, "input.kdbx"))
		if err := os.Chmod(src, 0o644); err != nil {
			t.Fatal(err)
		}
		out := filepath.Join(dir, "extracted.bin")
		c.Path = "keepassxc attachment-export"
		c.Args = []string{src, "Test", "data", out}
		fake(t, `umask 0; printf 'hello' > "$6"`)
		if got := r.Decide(handle(t.Context(), c)); got.Exit != 0 {
			t.Fatal(got)
		}
		info, err := os.Stat(out)
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm()&0o077 != 0 {
			t.Fatalf("wrapped output mode %o leaks group or other bits", info.Mode().Perm())
		}
	})
}

func TestDiagnosticsOnExitZero(t *testing.T) {
	t.Run("normal-warning-succeeds-without-leak", func(t *testing.T) {
		c, r := fixture(t)
		db := writeValidDB(t, filepath.Join(filepath.Dir(c.Args[0]), "base.kdbx"))
		c.Path = "keepassxc show"
		c.Args = []string{db, "Test", "Title"}
		fake(t, `printf 'Insert password to unlock\n' >&2; printf 'Test\n'`)
		for _, jsonMode := range []bool{true, false} {
			var buf bytes.Buffer
			call := c
			call.JSON = jsonMode
			call.Stdout = &buf
			outcome := handle(t.Context(), call)
			if got := r.Decide(outcome); got.Exit != 0 {
				t.Fatalf("json=%v: %+v", jsonMode, got)
			}
			data, _ := outcome.Data.(fields)
			if data["value"] != "Test" {
				t.Fatalf("json=%v: value=%v", jsonMode, data["value"])
			}
			if strings.Contains(buf.String(), "Insert password") {
				t.Fatalf("json=%v: diagnostic leaked to stdout: %q", jsonMode, buf.String())
			}
			if jsonMode && buf.Len() != 0 {
				t.Fatalf("json mode wrote stdout: %q", buf.String())
			}
		}
	})

	t.Run("oversized-diagnostic-fails-without-publishing", func(t *testing.T) {
		c, r := fixture(t)
		out := c.Args[0]
		flood := `x="xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx"; x="$x$x$x$x$x$x$x$x$x$x$x$x$x$x$x$x"; x="$x$x$x$x$x$x$x$x$x$x$x$x$x$x$x$x"; i=0; while [ "$i" -lt 65 ]; do printf '%s' "$x" >&2; i=$((i+1)); done`
		fake(t, `if [ "$1" = db-create ]; then echo staged > "$4"; `+flood+`; else echo '<KeePassFile><Root><Group><UUID>root</UUID></Group></Root></KeePassFile>'; fi`)
		if got := r.Decide(handle(t.Context(), c)); got.Lead != contract.Runtime || got.Exit != 1 {
			t.Fatalf("got %+v want RUNTIME exit 1", got)
		}
		if _, err := os.Stat(out); !os.IsNotExist(err) {
			t.Fatal("published file after oversized diagnostic")
		}
	})
}

func TestTwoModeStdoutPurity(t *testing.T) {
	check := func(name string, call provider.Call, wantExit int) {
		t.Helper()
		_, r := fixture(t)
		for _, jsonMode := range []bool{true, false} {
			var buf bytes.Buffer
			run := call
			run.JSON = jsonMode
			run.Stdout = &buf
			outcome := handle(t.Context(), run)
			if got := r.Decide(outcome); int(got.Exit) != wantExit {
				t.Fatalf("%s json=%v: exit=%d want %d (%+v)", name, jsonMode, got.Exit, wantExit, got)
			}
			if jsonMode {
				if buf.Len() != 0 {
					t.Fatalf("%s json mode emitted stdout: %q", name, buf.String())
				}
				continue
			}
			if wantExit == 0 {
				text := strings.TrimSpace(buf.String())
				if text == "" || strings.HasPrefix(text, "{") {
					t.Fatalf("%s human mode emitted %q", name, buf.String())
				}
			}
		}
	}

	readCall, _ := fixture(t)
	readDB := writeValidDB(t, filepath.Join(filepath.Dir(readCall.Args[0]), "base.kdbx"))
	readCall.Path = "keepassxc show"
	readCall.Args = []string{readDB, "Test", "Title"}
	fake(t, `printf 'Test\n'`)
	check("read", readCall, 0)

	dryCall, _ := fixture(t)
	dryCall.Flags["dry-run"] = "true"
	fake(t, `exit 99`)
	check("dry-run", dryCall, 0)
	dryOut := handle(t.Context(), dryCall)
	dryData, _ := dryOut.Data.(fields)
	checks, ok := dryData["pending_checks"].([]provider.PendingCheck)
	if !ok || len(checks) != 2 || checks[0].ID != "publication.link" || checks[1].ID != "keepassxc.verify" {
		t.Fatalf("unexpected pending_checks: %#v", dryData["pending_checks"])
	}

	fake(t, `if [ "$1" = db-create ]; then echo staged > "$4"; else echo '<KeePassFile><Root><Group><UUID>root</UUID></Group></Root></KeePassFile>'; fi`)
	writeJSON, _ := fixture(t)
	var jsonBuf bytes.Buffer
	writeJSON.JSON = true
	writeJSON.Stdout = &jsonBuf
	_, r := fixture(t)
	if got := r.Decide(handle(t.Context(), writeJSON)); got.Exit != 0 || jsonBuf.Len() != 0 {
		t.Fatalf("write json: %+v stdout=%q", got, jsonBuf.String())
	}

	writeHuman, _ := fixture(t)
	var humanBuf bytes.Buffer
	writeHuman.JSON = false
	writeHuman.Stdout = &humanBuf
	if got := r.Decide(handle(t.Context(), writeHuman)); got.Exit != 0 || strings.TrimSpace(humanBuf.String()) == "" || strings.HasPrefix(strings.TrimSpace(humanBuf.String()), "{") {
		t.Fatalf("write human: %+v stdout=%q", got, humanBuf.String())
	}

	refuseCall, _ := fixture(t)
	if err := os.WriteFile(refuseCall.Args[0], []byte("kept"), 0o600); err != nil {
		t.Fatal(err)
	}
	check("refusal", refuseCall, int(contract.ExitUsage))
}

func TestAllErrorCodesBothModes(t *testing.T) {
	assertBothJSONModes := func(t *testing.T, call provider.Call, r contract.Registry, want contract.Verdict) {
		t.Helper()
		for _, jsonMode := range []bool{true, false} {
			var buf bytes.Buffer
			run := call
			run.JSON = jsonMode
			run.Stdout = &buf
			if got := r.Decide(handle(t.Context(), run)); got != want {
				t.Fatalf("json=%v: got %+v want %+v", jsonMode, got, want)
			}
			if jsonMode && buf.Len() != 0 {
				t.Fatalf("json=%v: wrote stdout %q", jsonMode, buf.String())
			}
		}
	}

	t.Run("prereq-missing-empty-path", func(t *testing.T) {
		c, r := fixture(t)
		dir := filepath.Dir(c.Args[0])
		t.Setenv("PATH", "")
		want := contract.Verdict{Lead: contract.PrereqMissing, Exit: 78}
		providertest.Refuses(t, Provider, c, want, dir)
		assertBothJSONModes(t, c, r, want)
	})

	t.Run("preparation-refusals", func(t *testing.T) {
		c, r := fixture(t)
		dir := filepath.Dir(c.Args[0])
		fake(t, "exit 99")

		if err := os.WriteFile(c.Args[0], []byte("kept"), 0o600); err != nil {
			t.Fatal(err)
		}
		wantExists := contract.Verdict{Lead: "KEEPASSXC_OUTPUT_EXISTS", Exit: contract.ExitUsage}
		providertest.Refuses(t, Provider, c, wantExists, dir)
		assertBothJSONModes(t, c, r, wantExists)

		c.Args[0] = dir + "/missing/../out"
		wantUsage := contract.Verdict{Lead: contract.UsageInvalid, Exit: contract.ExitUsage}
		providertest.Refuses(t, Provider, c, wantUsage, dir)
		assertBothJSONModes(t, c, r, wantUsage)

		xmlFile := filepath.Join(dir, "dangling.xml")
		const dangling = `<KeePassFile><Root><Group><UUID>g</UUID><Entry><UUID>e</UUID><Binary><Value Ref="0"/></Binary></Entry></Group></Root></KeePassFile>`
		if err := os.WriteFile(xmlFile, []byte(dangling), 0o600); err != nil {
			t.Fatal(err)
		}
		c.Path = "keepassxc import"
		c.Args = []string{xmlFile, filepath.Join(dir, "new.kdbx")}
		wantIncomplete := contract.Verdict{Lead: "KEEPASSXC_INCOMPLETE_XML", Exit: contract.ExitUsage}
		providertest.Refuses(t, Provider, c, wantIncomplete, dir)
		assertBothJSONModes(t, c, r, wantIncomplete)
	})

	t.Run("execution-refusals", func(t *testing.T) {
		cases := []struct {
			name   string
			script string
			want   contract.Verdict
		}{
			{"unlock", "echo 'Error while reading the database: Invalid credentials were provided, please try again.' >&2; exit 1", contract.Verdict{Lead: "KEEPASSXC_UNLOCK_FAILED", Exit: contract.ExitUsage}},
			{"not-found", "echo 'Could not find entry with path Missing.' >&2; exit 1", contract.Verdict{Lead: "KEEPASSXC_NOT_FOUND", Exit: contract.ExitUsage}},
			{"name-exists", "echo 'Group Group already exists!' >&2; exit 1", contract.Verdict{Lead: "KEEPASSXC_NAME_EXISTS", Exit: contract.ExitUsage}},
			{"runtime", "echo 'unexpected failure' >&2; exit 1", contract.Verdict{Lead: contract.Runtime, Exit: 1}},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				c, r := fixture(t)
				db := writeValidDB(t, filepath.Join(filepath.Dir(c.Args[0]), "base.kdbx"))
				c.Path = "keepassxc db-info"
				c.Args = []string{db}
				fake(t, tc.script)
				assertBothJSONModes(t, c, r, tc.want)
			})
		}
		t.Run("empty-attachment", func(t *testing.T) {
			c, r := fixture(t)
			out := c.Args[0]
			db := writeValidDB(t, filepath.Join(filepath.Dir(out), "base.kdbx"))
			c.Path = "keepassxc attachment-export"
			c.Args = []string{db, "Test", "zero", out}
			fake(t, `: > "$6"`)
			assertBothJSONModes(t, c, r, contract.Verdict{Lead: "KEEPASSXC_EMPTY_ATTACHMENT", Exit: contract.ExitUsage})
			if _, err := os.Stat(out); !os.IsNotExist(err) {
				t.Fatal("published empty attachment")
			}
		})
	})
}
