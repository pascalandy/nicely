package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/pascalandy/nicely/sdk/i18n"
)

// installAuthFixture installs a manifest-only fixture declaring openai and
// anthropic so auth status displays env, keychain, and missing rows together.
func installAuthFixture(t *testing.T, dataDir string) {
	t.Helper()
	extDir := filepath.Join(dataDir, "nicely", "extensions")
	if err := os.MkdirAll(extDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(extDir, "ncly-authtbl"), []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	manifest := `format_version = 1
contract_version = 1
domain = "authtbl"

[[commands]]
path = "authtbl"
summary = "authtbl.summary"

[[commands]]
path = "authtbl check"
summary = "authtbl.summary"
requires = { keys = ["openai", "anthropic"] }
`
	if err := os.WriteFile(filepath.Join(extDir, "ncly-authtbl.toml"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	locDir := filepath.Join(extDir, "ncly-authtbl.locales")
	if err := os.MkdirAll(locDir, 0o755); err != nil {
		t.Fatal(err)
	}
	en := "[\"authtbl.summary\"]\ndescription = \"Fixture.\"\nother = \"Auth table fixture\"\n"
	if err := os.WriteFile(filepath.Join(locDir, "en.toml"), []byte(en), 0o644); err != nil {
		t.Fatal(err)
	}
}

func assertDescribeColumnsAligned(t *testing.T, text, rawJSON string) {
	t.Helper()
	if err := checkDescribeColumnsAligned(text, rawJSON); err != nil {
		t.Error(err)
	}
}

func checkDescribeColumnsAligned(text, rawJSON string) error {
	var rep struct {
		Commands []struct {
			Path    string `json:"path"`
			Summary string `json:"summary"`
		} `json:"commands"`
	}
	if err := json.Unmarshal([]byte(rawJSON), &rep); err != nil {
		return err
	}
	lines := strings.Split(strings.TrimRight(text, "\n"), "\n")
	if len(lines) != len(rep.Commands) {
		return fmt.Errorf("describe line count %d != json count %d", len(lines), len(rep.Commands))
	}
	cols := make([]int, 0, len(lines))
	for i, cmd := range rep.Commands {
		line := lines[i]
		if !strings.HasPrefix(line, cmd.Path) || !strings.HasSuffix(line, cmd.Summary) {
			return fmt.Errorf("describe line %d mismatch: %q", i, line)
		}
		prefix := line[:len(line)-len(cmd.Summary)]
		if len(prefix)-len(cmd.Path) < 2 {
			return fmt.Errorf("describe line %d gap < 2 spaces: %q", i, line)
		}
		cols = append(cols, ansi.StringWidth(prefix))
	}
	return checkAllEqualWidths("describe summary column", cols)
}

func assertAuthStatusColumnsAligned(t *testing.T, p *i18n.Printer, text, rawJSON string) {
	t.Helper()
	var rep struct {
		Keychain string `json:"keychain"`
		Services []struct {
			Service string `json:"service"`
			Source  string `json:"source"`
			Code    string `json:"code"`
		} `json:"services"`
	}
	if err := json.Unmarshal([]byte(rawJSON), &rep); err != nil {
		t.Fatalf("auth status json: %v", err)
	}
	lines := strings.Split(strings.TrimRight(text, "\n"), "\n")
	if len(lines) < 3 {
		t.Fatalf("auth status output too short:\n%s", text)
	}
	keychainLabel := p.T("auth.keychain_label")
	if !strings.HasPrefix(lines[0], keychainLabel) {
		t.Fatalf("auth status line 0 %q lacks label %q", lines[0], keychainLabel)
	}
	rest0 := lines[0][len(keychainLabel):]
	pad0 := len(rest0) - len(strings.TrimLeft(rest0, " "))
	col1 := []int{ansi.StringWidth(keychainLabel) + pad0}
	var col2 []int

	sources := map[string]string{
		"env":      p.T("auth.source_env"),
		"keychain": p.T("auth.source_keychain"),
		"none":     p.T("auth.source_none"),
	}
	idx := 2
	for _, s := range rep.Services {
		line := lines[idx]
		idx++
		if !strings.HasPrefix(line, s.Service) {
			t.Fatalf("auth status line %q lacks service %q", line, s.Service)
		}
		afterSvc := line[len(s.Service):]
		trimmedSvc := strings.TrimLeft(afterSvc, " ")
		col1 = append(col1, ansi.StringWidth(line[:len(line)-len(trimmedSvc)]))
		srcLabel := sources[s.Source]
		if !strings.HasPrefix(trimmedSvc, srcLabel) {
			t.Fatalf("auth status line %q lacks source %q", line, srcLabel)
		}
		afterSrc := trimmedSvc[len(srcLabel):]
		if trimmedGrants := strings.TrimLeft(afterSrc, " "); trimmedGrants != "" {
			col2 = append(col2, ansi.StringWidth(line[:len(line)-len(trimmedGrants)]))
		}
		if s.Code != "" {
			for range 2 {
				pline := lines[idx]
				idx++
				lead := len(pline) - len(strings.TrimLeft(pline, " "))
				col1 = append(col1, lead)
			}
		}
	}
	assertAllEqualWidths(t, "auth status column 1", col1, text)
	assertAllEqualWidths(t, "auth status column 2 (grants)", col2, text)
}

func assertRunListColumnsAligned(t *testing.T, p *i18n.Printer, text, rawJSON string) {
	t.Helper()
	var rep struct {
		Runs []struct {
			RunID     string   `json:"run_id"`
			Status    string   `json:"status"`
			StartedAt string   `json:"started_at"`
			Path      string   `json:"path"`
			ItemCount int      `json:"item_count"`
			Keys      []string `json:"keys"`
		} `json:"runs"`
	}
	if err := json.Unmarshal([]byte(rawJSON), &rep); err != nil {
		t.Fatalf("run list json: %v", err)
	}
	lines := strings.Split(strings.TrimRight(text, "\n"), "\n")
	headers := []string{
		p.T("run.list.column_run"),
		p.T("run.list.column_status"),
		p.T("run.list.column_started"),
		p.T("run.list.column_command"),
		p.T("run.list.column_items"),
	}
	cols := make([][]int, 5)
	recordRow := func(line string, cells []string) {
		pos := 0
		for i, cell := range cells {
			rel := strings.Index(line[pos:], cell)
			if rel < 0 {
				t.Fatalf("run list line %q missing cell %d (%q) after %d", line, i, cell, pos)
			}
			if i > 0 && rel < 2 {
				t.Fatalf("run list line %q gap < 2 spaces before cell %d (%q)", line, i, cell)
			}
			at := pos + rel
			cols[i] = append(cols[i], ansi.StringWidth(line[:at]))
			pos = at + len(cell)
		}
	}
	recordRow(lines[0], headers)
	idx := 1
	for _, r := range rep.Runs {
		date := r.StartedAt[:10]
		recordRow(lines[idx], []string{r.RunID, r.Status, date, r.Path, p.Number(float64(r.ItemCount), 0)})
		idx += 1 + len(r.Keys)
	}
	for i := range cols {
		assertAllEqualWidths(t, "run list column", cols[i], text)
	}
}

func assertTurkishHeadings(t *testing.T, h *langHarness, homeDir string, env []string, p *i18n.Printer) {
	t.Helper()
	_, rootHelp, _ := h.runNcly(t, homeDir, env, "--lang", "tr", "--help")
	_, subHelp, _ := h.runNcly(t, homeDir, env, "--lang", "tr", "auth", "login", "--help")
	_, viewOut, _ := h.runNcly(t, homeDir, env, "--lang", "tr", "run", "view", "run-alpha")
	rootPlain := ansi.Strip(rootHelp)
	subPlain := ansi.Strip(subHelp)
	viewPlain := ansi.Strip(viewOut)

	checkHeading := func(page, key string) string {
		val := p.T(key)
		if !strings.Contains(page, "\n"+val+"\n") {
			t.Errorf("tr %s (%q) missing from output:\n%s", key, val, page)
		}
		if strings.ContainsAny(val, "iı") || strings.Contains(val, "I\u0307") {
			t.Errorf("tr %s (%q) has broken Turkish uppercase casing", key, val)
		}
		return val
	}
	for _, key := range []string{"help.usage", "help.commands", "help.extensions", "help.flags", "help.examples"} {
		checkHeading(rootPlain, key)
	}
	checkHeading(subPlain, "help.global_flags")
	inputsHeading := checkHeading(viewPlain, "run.view.inputs")
	if !strings.ContainsRune(inputsHeading, 'İ') {
		t.Errorf("tr run.view.inputs (%q) must show dotted İ", inputsHeading)
	}
}

func checkAllEqualWidths(label string, widths []int) error {
	if len(widths) < 2 {
		return fmt.Errorf("%s: need at least 2 rows to verify alignment, got %d", label, len(widths))
	}
	for i := 1; i < len(widths); i++ {
		if widths[i] != widths[0] {
			return fmt.Errorf("%s: row %d starts at display width %d, want %d", label, i, widths[i], widths[0])
		}
	}
	return nil
}

func assertAllEqualWidths(t *testing.T, label string, widths []int, full string) {
	t.Helper()
	if err := checkAllEqualWidths(label, widths); err != nil {
		t.Errorf("%v\n%s", err, full)
	}
}

// TestColumnAlignmentDetectsMisalignedWidth proves the alignment checker fails
// when a double-width character shifts a column by byte length instead of display width.
func TestColumnAlignmentDetectsMisalignedWidth(t *testing.T) {
	rawJSON := `{"commands":[{"path":"日本語","summary":"S1"},{"path":"ab","summary":"S2"}]}`
	aligned := "日本語  S1\nab      S2\n"
	if err := checkDescribeColumnsAligned(aligned, rawJSON); err != nil {
		t.Fatalf("aligned table rejected: %v", err)
	}
	misaligned := "日本語  S1\nab         S2\n"
	if err := checkDescribeColumnsAligned(misaligned, rawJSON); err == nil {
		t.Fatalf("misaligned table unexpectedly passed")
	}
}
