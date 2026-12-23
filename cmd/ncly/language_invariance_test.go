package main

import (
	"os"
	"path/filepath"
	"testing"
)

type invarianceCase struct {
	name     string
	args     []string
	wantExit int
	noGzip   bool
	// expectStream is "stdout" for successes and reports, or "stderr" for errors.
	expectStream string
}

type invarianceRun struct {
	exit   int
	stdout string
	stderr string
	doc    any
}

// TestLanguageJSONInvariance proves AC-09 across en, en-XA, and every active
// released language. Machine fields, exit codes, and command hints never vary.
func TestLanguageJSONInvariance(t *testing.T) {
	t.Parallel()
	h := newLangHarness(t)
	shared := t.TempDir()
	configDir := filepath.Join(shared, "config")
	dataDir := filepath.Join(shared, "data")
	stateDir := filepath.Join(shared, "state")
	for _, d := range []string{configDir, dataDir, stateDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	h.installLangProviders(t, dataDir, "hello", "keyed", "gzip")
	seedSampleRuns(t, stateDir)

	cases := []invarianceCase{
		{name: "success_run_list", args: []string{"run", "list", "--json"}, wantExit: 0, expectStream: "stdout"},
		{name: "success_skill_list", args: []string{"skill", "list", "--json"}, wantExit: 0, expectStream: "stdout"},
		{name: "success_skill_view", args: []string{"skill", "view", "nicely", "--json"}, wantExit: 0, expectStream: "stdout"},
		{name: "success_hello_run", args: []string{"hello", "run", "Ada", "--json"}, wantExit: 0, expectStream: "stdout"},
		{name: "success_hello_warning", args: []string{"hello", "run", "--json"}, wantExit: 0, expectStream: "stdout"},
		{name: "success_gzip_compress", args: []string{"gzip", "compress", "in.txt", "out.gz", "--json"}, wantExit: 0, expectStream: "stdout"},
		{name: "usage_unknown_command", args: []string{"nope", "--json"}, wantExit: 2, expectStream: "stderr"},
		{name: "usage_hello_empty", args: []string{"hello", "run", "--greeting", "", "--json"}, wantExit: 2, expectStream: "stderr"},
		{name: "not_found_describe", args: []string{"describe", "nope", "--json"}, wantExit: 2, expectStream: "stderr"},
		{name: "not_found_skill", args: []string{"skill", "view", "missing-skill", "--json"}, wantExit: 2, expectStream: "stderr"},
		{name: "not_found_run_view", args: []string{"run", "view", "missing-run", "--json"}, wantExit: 2, expectStream: "stderr"},
		{name: "confirm_required_core", args: []string{"auth", "logout", "openai", "--json"}, wantExit: 2, expectStream: "stderr"},
		{name: "confirm_required_provider", args: []string{"gzip", "compress", "in.txt", "existing.gz", "--json"}, wantExit: 2, expectStream: "stderr"},
		{name: "prereq_missing_provider", args: []string{"gzip", "compress", "in.txt", "out-prereq.gz", "--json"}, wantExit: 78, noGzip: true, expectStream: "stderr"},
		{name: "report_doctor", args: []string{"doctor", "--json"}, wantExit: 78, expectStream: "stdout"},
		{name: "report_hello_check", args: []string{"hello", "check", "--json"}, wantExit: 78, expectStream: "stdout"},
		{name: "report_auth_status", args: []string{"auth", "status", "--json"}, wantExit: 78, expectStream: "stdout"},
		{name: "describe_list", args: []string{"describe", "--json"}, wantExit: 0, expectStream: "stdout"},
		{name: "describe_detail_core", args: []string{"describe", "auth", "login", "--json"}, wantExit: 0, expectStream: "stdout"},
		{name: "describe_detail_provider", args: []string{"describe", "gzip", "compress", "--json"}, wantExit: 0, expectStream: "stdout"},
		{name: "dry_run_core", args: []string{"auth", "login", "deepgram", "--dry-run", "--json"}, wantExit: 0, expectStream: "stdout"},
		{name: "dry_run_fixture", args: []string{"hello", "pick", "Ada", "--mood", "calm", "--left", "--dry-run", "--json"}, wantExit: 0, expectStream: "stdout"},
		{name: "dry_run_provider", args: []string{"gzip", "compress", "in.txt", "out-dry.gz", "--dry-run", "--json"}, wantExit: 0, expectStream: "stdout"},
		{name: "provider_error_fixture", args: []string{"hello", "run", "--grumpy", "--json"}, wantExit: 1, expectStream: "stderr"},
		{name: "provider_error_real", args: []string{"gzip", "compress", "missing.txt", "out-miss.gz", "--json"}, wantExit: 2, expectStream: "stderr"},
	}

	runAll := func(t *testing.T, lang string) map[string]invarianceRun {
		t.Helper()
		homeDir := t.TempDir()
		cacheDir := t.TempDir()
		workDir := t.TempDir()
		seedTestKeychain(t, homeDir, map[string]string{"openai": "sk-test-openai"})
		if err := os.WriteFile(filepath.Join(workDir, "in.txt"), []byte("nicely i18n payload\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(workDir, "existing.gz"), []byte("occupied"), 0o644); err != nil {
			t.Fatal(err)
		}
		results := make(map[string]invarianceRun, len(cases))
		for _, tc := range cases {
			path := h.pathWithTools
			if tc.noGzip {
				path = h.pathNoGzip
			}
			env := buildEnv(envOpts{
				home:      homeDir,
				configDir: configDir,
				dataDir:   dataDir,
				stateDir:  stateDir,
				cacheDir:  cacheDir,
				path:      path,
			})
			args := append([]string{"--lang", lang}, tc.args...)
			code, stdout, stderr := h.runNcly(t, workDir, env, args...)
			if code != tc.wantExit {
				t.Fatalf("%s (%s): exit %d, want %d\nstdout=%s\nstderr=%s", tc.name, lang, code, tc.wantExit, stdout, stderr)
			}
			raw := stdout
			other := stderr
			if tc.expectStream == "stderr" {
				raw, other = stderr, stdout
			}
			if other != "" {
				t.Fatalf("%s (%s): unexpected output on other stream: %q", tc.name, lang, other)
			}
			doc := decodeSingleJSONLine(t, tc.name+" ("+lang+")", raw)
			results[tc.name] = invarianceRun{exit: code, stdout: stdout, stderr: stderr, doc: doc}
		}
		return results
	}

	baseline := runAll(t, "en")
	langs := append([]string{"en-XA"}, activeLanguages(t)...)
	for _, lang := range langs {
		t.Run(lang, func(t *testing.T) {
			t.Parallel()
			got := runAll(t, lang)
			humanDiffs := 0
			for _, tc := range cases {
				base := baseline[tc.name]
				cur := got[tc.name]
				if cur.exit != base.exit {
					t.Errorf("%s: exit %d != en %d", tc.name, cur.exit, base.exit)
					continue
				}
				diffs, changed := compareInvarianceJSON("$", "$", base.doc, cur.doc, nil, lang)
				humanDiffs += changed
				for _, d := range diffs {
					t.Errorf("%s: %s", tc.name, d)
				}
			}
			if humanDiffs == 0 {
				t.Errorf("%s: zero human-text differences from en; translation may not have loaded", lang)
			}
		})
	}
}
