package cli

import (
	"bytes"
	"io/fs"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/charmbracelet/x/ansi"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/record"
)

func TestWriteEntriesAlignsDoubleWidth(t *testing.T) {
	var buf bytes.Buffer
	err := writeEntries(&buf, []entry{
		{Path: "日本語", Summary: "S1"},
		{Path: "ab", Summary: "S2"},
	})
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimRight(buf.String(), "\n"), "\n")
	if len(lines) != 2 {
		t.Fatalf("got %d lines: %q", len(lines), buf.String())
	}
	colOf := func(line, sub string) int {
		t.Helper()
		before, _, found := strings.Cut(line, sub)
		if !found {
			t.Fatalf("line %q missing %q", line, sub)
		}
		return ansi.StringWidth(before)
	}
	if c1, c2 := colOf(lines[0], "S1"), colOf(lines[1], "S2"); c1 != c2 {
		t.Fatalf("summaries misaligned: %d vs %d\n%s", c1, c2, buf.String())
	}
}

func TestCoreColumnsAlignDoubleWidth(t *testing.T) {
	overlay := fstest.MapFS{
		"en.toml": {Data: []byte("")},
		"ja.toml": {Data: []byte(`
["run.list.column_run"]
description = "Test header."
other = "実行"

["run.list.column_status"]
description = "Test header."
other = "状態"

["run.list.column_started"]
description = "Test header."
other = "開始"

["run.list.column_command"]
description = "Test header."
other = "コマンド"

["run.list.column_items"]
description = "Test header."
other = "項目"

["run.view.status"]
description = "Test label."
other = "状態"

["run.view.active"]
description = "Test label."
other = "実行中"

["run.view.started"]
description = "Test label."
other = "開始日時"

["run.view.updated"]
description = "Test label."
other = "更新"

["run.view.attempts"]
description = "Test label."
other = "試行回数"

["run.view.ncly"]
description = "Test label."
other = "ncly"

["auth.state_available"]
description = "Test state."
other = "利用可能"

["auth.source_env"]
description = "Test source."
other = "環境"

["auth.source_keychain"]
description = "Test source."
other = "キーチェーン"

["auth.source_none"]
description = "Test source."
other = "なし"

["auth.grant_granted"]
description = "Test grant."
other = "{{.Domain}}: 許可"
`)},
	}
	own, err := fs.Sub(locales, "locales")
	if err != nil {
		t.Fatal(err)
	}
	cats, err := i18n.Load(i18n.Locales(), own, overlay)
	if err != nil {
		t.Fatal(err)
	}
	p := cats.Printer("ja")

	colOf := func(t *testing.T, line, sub string) int {
		t.Helper()
		before, _, found := strings.Cut(line, sub)
		if !found {
			t.Fatalf("line %q missing %q", line, sub)
		}
		return ansi.StringWidth(before)
	}

	t.Run("writeRuns", func(t *testing.T) {
		var buf bytes.Buffer
		started := time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC)
		err := writeRuns(&buf, p, runList{Runs: []runEntry{{
			RunID: "run-a", Status: "completed", Path: "agent run", ItemCount: 7, started: started,
		}}})
		if err != nil {
			t.Fatal(err)
		}
		lines := strings.Split(strings.TrimRight(ansi.Strip(buf.String()), "\n"), "\n")
		if c1, c2 := colOf(t, lines[0], "開始"), colOf(t, lines[1], "2026-12-23"); c1 != c2 {
			t.Fatalf("started column misaligned: %d vs %d\n%s", c1, c2, buf.String())
		}
		if c1, c2 := colOf(t, lines[0], "項目"), colOf(t, lines[1], "7"); c1 != c2 {
			t.Fatalf("items column misaligned: %d vs %d\n%s", c1, c2, buf.String())
		}
	})

	t.Run("writeRun", func(t *testing.T) {
		var buf bytes.Buffer
		rec := &record.Record{
			Path: "agent run", Status: record.Completed,
			StartedAt: "2026-12-23T10:00:00Z", UpdatedAt: "2026-12-23T10:01:00Z",
			Attempts: 2, NclyVersion: "v1.0.0",
		}
		if err := writeRun(&buf, p, "r1", rec, nil, false); err != nil {
			t.Fatal(err)
		}
		lines := strings.Split(strings.TrimRight(ansi.Strip(buf.String()), "\n"), "\n")
		if c1, c2 := colOf(t, lines[1], "completed"), colOf(t, lines[6], "v1.0.0"); c1 != c2 {
			t.Fatalf("run values misaligned: %d vs %d\n%s", c1, c2, buf.String())
		}
	})

	t.Run("writeServices", func(t *testing.T) {
		var buf bytes.Buffer
		err := writeServices(&buf, p, statusReport{
			Keychain: "available",
			Services: []serviceEntry{
				{Service: "deepgram", Source: sourceEnv, Grants: []grantEntry{{Domain: "hello", Granted: true}}},
				{Service: "openai", Source: sourceKeychain, Grants: []grantEntry{{Domain: "hello", Granted: true}}},
			},
		})
		if err != nil {
			t.Fatal(err)
		}
		lines := strings.Split(strings.TrimRight(ansi.Strip(buf.String()), "\n"), "\n")
		if c1, c2 := colOf(t, lines[2], "hello: 許可"), colOf(t, lines[3], "hello: 許可"); c1 != c2 {
			t.Fatalf("grants column misaligned: %d vs %d\n%s", c1, c2, buf.String())
		}
	})
}
