package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/pascalandy/nicely/sdk/i18n"
)

// TestLanguageColumnAlignment proves AC-10 across en, en-XA, and every active
// released language. It checks display-width alignment on help, doctor,
// describe, auth status, and run list, plus Turkish İ and French 1,5 Mo.
func TestLanguageColumnAlignment(t *testing.T) {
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
	installAuthFixture(t, dataDir)
	seedSampleRuns(t, stateDir)

	langs := append([]string{"en", "en-XA"}, activeLanguages(t)...)
	for _, lang := range langs {
		t.Run(lang, func(t *testing.T) {
			t.Parallel()
			homeDir := t.TempDir()
			cacheDir := t.TempDir()
			seedTestKeychain(t, homeDir, map[string]string{"openai": "sk-test-openai"})
			env := buildEnv(envOpts{
				home:      homeDir,
				configDir: configDir,
				dataDir:   dataDir,
				stateDir:  stateDir,
				cacheDir:  cacheDir,
				path:      h.pathWithTools,
				extra:     map[string]string{"DEEPGRAM_API_KEY": "dg-test-env"},
			})
			p := loadOwnerPrinter(t, lang, "sdk/i18n/locales", "internal/cli/locales")

			// 1. Help pages: root help and subcommand flags.
			for _, args := range [][]string{{"--help"}, {"run", "list", "--help"}} {
				code, out, errOut := h.runNcly(t, homeDir, env, append([]string{"--lang", lang}, args...)...)
				if code != 0 {
					t.Fatalf("%s %v failed (%d): %s", lang, args, code, errOut)
				}
				assertHelpColumnsAligned(t, p, ansi.Strip(out))
			}

			// 2. Doctor report (pass, warn, and fail rows with hint lines).
			code, docOut, _ := h.runNcly(t, homeDir, env, "--lang", lang, "doctor")
			jCode, docJSON, _ := h.runNcly(t, homeDir, env, "--lang", lang, "doctor", "--json")
			if code != jCode {
				t.Fatalf("%s doctor exit mismatch: text=%d json=%d", lang, code, jCode)
			}
			assertDoctorColumnsAligned(t, ansi.Strip(docOut), docJSON)

			// 3. Describe listing.
			code, descOut, errOut := h.runNcly(t, homeDir, env, "--lang", lang, "describe")
			if code != 0 {
				t.Fatalf("%s describe failed (%d): %s", lang, code, errOut)
			}
			_, descJSON, _ := h.runNcly(t, homeDir, env, "--lang", lang, "describe", "--json")
			assertDescribeColumnsAligned(t, ansi.Strip(descOut), descJSON)

			// 4. Auth status table (env, keychain, and missing/fail rows).
			code, authOut, _ := h.runNcly(t, homeDir, env, "--lang", lang, "auth", "status")
			jCode, authJSON, _ := h.runNcly(t, homeDir, env, "--lang", lang, "auth", "status", "--json")
			if code != jCode {
				t.Fatalf("%s auth status exit mismatch: text=%d json=%d", lang, code, jCode)
			}
			assertAuthStatusColumnsAligned(t, p, ansi.Strip(authOut), authJSON)

			// 5. Run list table (header plus two rows).
			code, runOut, errOut := h.runNcly(t, homeDir, env, "--lang", lang, "run", "list")
			if code != 0 {
				t.Fatalf("%s run list failed (%d): %s", lang, code, errOut)
			}
			_, runJSON, _ := h.runNcly(t, homeDir, env, "--lang", lang, "run", "list", "--json")
			assertRunListColumnsAligned(t, p, ansi.Strip(runOut), runJSON)

			// End-to-end French size check with non-breaking space.
			if lang == "fr-CA" {
				code, viewOut, errOut := h.runNcly(t, homeDir, env, "--lang", lang, "run", "view", "run-alpha")
				if code != 0 {
					t.Fatalf("fr-CA run view failed (%d): %s", code, errOut)
				}
				if !strings.Contains(ansi.Strip(viewOut), "1,5\u00a0Mo") {
					t.Errorf("fr-CA run view lacks 1,5\\u00a0Mo:\n%s", ansi.Strip(viewOut))
				}
			}

			// Turkish uppercase heading check: exact catalog case and dotted İ.
			if lang == "tr" {
				assertTurkishHeadings(t, h, homeDir, env, p)
			}
		})
	}
}

func assertHelpColumnsAligned(t *testing.T, p *i18n.Printer, text string) {
	t.Helper()
	colonSections := map[string]bool{
		p.T("help.commands"):   true,
		p.T("help.extensions"): true,
	}
	flagSections := map[string]bool{
		p.T("help.flags"):        true,
		p.T("help.global_flags"): true,
	}
	mode := ""
	cols := map[string][]int{}
	for _, line := range strings.Split(strings.TrimRight(text, "\n"), "\n") {
		if line == "" {
			mode = ""
			continue
		}
		if !strings.HasPrefix(line, "  ") {
			if colonSections[line] || flagSections[line] {
				mode = line
			} else {
				mode = ""
			}
			continue
		}
		if mode == "" {
			continue
		}
		var col int
		if colonSections[mode] {
			idx := strings.IndexByte(line, ':')
			if idx < 0 {
				t.Fatalf("help section %q line lacks colon: %q", mode, line)
			}
			rest := line[idx+1:]
			trimmed := strings.TrimLeft(rest, " ")
			if len(rest)-len(trimmed) < 2 {
				t.Fatalf("help section %q gap < 2 spaces: %q", mode, line)
			}
			col = ansi.StringWidth(line[:len(line)-len(trimmed)])
		} else {
			flagIdx := strings.Index(line, "--")
			if flagIdx < 0 {
				t.Fatalf("help flag line lacks --: %q", line)
			}
			gap := strings.Index(line[flagIdx:], "  ")
			if gap < 0 {
				t.Fatalf("help flag line lacks column gap: %q", line)
			}
			afterGap := line[flagIdx+gap:]
			trimmed := strings.TrimLeft(afterGap, " ")
			col = ansi.StringWidth(line[:len(line)-len(trimmed)])
		}
		cols[mode] = append(cols[mode], col)
	}
	if len(cols) == 0 {
		t.Fatalf("no help column sections found in:\n%s", text)
	}
	for sec, widths := range cols {
		assertAllEqualWidths(t, "help "+sec, widths, text)
	}
}

func assertDoctorColumnsAligned(t *testing.T, text, rawJSON string) {
	t.Helper()
	var rep struct {
		Checks []struct {
			ID      string `json:"id"`
			Code    string `json:"code"`
			Message string `json:"message"`
			Hint    string `json:"hint"`
		} `json:"checks"`
	}
	if err := json.Unmarshal([]byte(rawJSON), &rep); err != nil {
		t.Fatalf("doctor json: %v", err)
	}
	lines := strings.Split(strings.TrimRight(text, "\n"), "\n")
	var col1, col2 []int
	lineIdx := 0
	for _, c := range rep.Checks {
		if lineIdx >= len(lines) {
			t.Fatalf("doctor output ran out of lines at check %s", c.ID)
		}
		line := lines[lineIdx]
		lineIdx++
		beforeID, afterID, found := strings.Cut(line, c.ID)
		if !found {
			t.Fatalf("doctor line %q missing id %q", line, c.ID)
		}
		col1 = append(col1, ansi.StringWidth(beforeID))
		gap, _, found := strings.Cut(afterID, c.Message)
		if !found {
			t.Fatalf("doctor line %q missing message %q", line, c.Message)
		}
		col2 = append(col2, ansi.StringWidth(beforeID+c.ID+gap))

		if c.Hint != "" {
			if lineIdx >= len(lines) {
				t.Fatalf("doctor output missing hint line for %s", c.ID)
			}
			hline := lines[lineIdx]
			lineIdx++
			beforeCode, afterCode, found := strings.Cut(hline, c.Code)
			if !found {
				t.Fatalf("doctor hint line %q missing code %q", hline, c.Code)
			}
			col1 = append(col1, ansi.StringWidth(beforeCode))
			trimmed := strings.TrimLeft(afterCode, " ")
			padLen := len(afterCode) - len(trimmed)
			if padLen < 2 {
				t.Fatalf("doctor hint gap < 2 spaces: %q", hline)
			}
			col2 = append(col2, ansi.StringWidth(beforeCode+c.Code+afterCode[:padLen]))
		}
	}
	assertAllEqualWidths(t, "doctor column 1 (id/code)", col1, text)
	assertAllEqualWidths(t, "doctor column 2 (message/hint)", col2, text)
}
