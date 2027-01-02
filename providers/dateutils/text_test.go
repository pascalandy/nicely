package dateutils

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/providers/dateutils/client"
	"github.com/pascalandy/nicely/sdk/contract"
)

// echoText is a dateadd that reads each value and changes nothing.
func echoText(t *testing.T) {
	t.Helper()
	seen := filepath.Join(t.TempDir(), "stdin")
	names := `more() { while read -r l; do echo "$1"; done; exit 0; }
case "$*" in
*--format=%a*) echo 'lun.\x02lundi'; echo 'Пн\x02Среда'; echo '月\x02月曜日'; echo 'Máirt\x02Dé Máirt'; echo '월\x02월요일'; echo 'ig.\x02igandea'; echo 'شنبه\x02شنبه'; echo 'سه\u200cشنبه\x02سه\u200cشنبه'; for i in 1 2 3 4 5 6 7 8; do read -r l; done; more 'mar.\x02mardi';;
*--format=%b*) echo 'mars\x02mars'; echo 'мар\x02март'; echo 'മാര്\u200d\x02മാര്\u200dച്ച്'; echo ' 3月\x023月'; echo 'Mae \x02Mae'; echo ' 3월\x023월'; echo 'urt\x02urtarrila'; for i in 1 2 3 4 5 6 7; do read -r l; done; more 'févr.\x022月';; esac
`
	names = strings.NewReplacer(`\x02`, "\x02", `\u200c`, "\u200c", `\u200d`, "\u200d").Replace(names)
	fake(t, "0.4.11", names+`cat() { while IFS= read -r l; do l=${l%$(printf '\001')}; case "$l" in *soon*|*март*|*ച്ച്*|*曜日*|*월요일*|*igandea*|*urtarrila*|*Dé*|*dé*) echo;; *:*) [ -n "$probe" ] && echo 2012-01-31T10:00:00 || echo "<$l>";; *) [ -n "$probe" ] && echo 2012-01-31 || echo "<$l>";; esac; done; }
/bin/cat > '`+seen+`'; cat < '`+seen+`'`)
}

// TestTextValues shows which parts of a text are values.
// The brackets stand around each one, as dateadd gets it.
func TestTextValues(t *testing.T) {
	for _, tc := range []struct{ text, want, format string }{
		{"due 2026-01-31, (2026-1-5)\r\nend", "due <2026-01-31>, (<2026-1-5>)\r\nend", ""},
		{"id 2012-03-01-04 and 12012-03-01 2012-03-011 2012-13-01", "id 2012-03-01-04 and 12012-03-01 2012-03-011 2012-13-01", ""},
		{"2012-01-31T10:61:00 2012-01-31T10 2012-01-31T10:00:005", "2012-01-31T10:61:00 2012-01-31T10 2012-01-31T10:00:005", ""},
		{"2012-01-31 10:61 2012-01-31 5:7 2012-01-31:10:00", "<2012-01-31> 10:61 <2012-01-31> 5:7 <2012-01-31>:10:00", ""},
		{"2012-01-31 9:30: go 2012-01-31T10:00:00.5", "<2012-01-31 9:30>: go 2012-01-31T10:00:00.5", ""},
		{"2026-01-31T23:30:00.123-05", "2026-01-31T23:30:00.123-05", ""},
		{"2026-01-31 23:30:00.123-05", "2026-01-31 23:30:00.123-05", ""},
		{"2026-01-31T23:30:00.5", "2026-01-31T23:30:00.5", ""},
		{"2026-01-31T23:30:00.123Z and 2026-01-31T23:30:00.123+0530", "2026-01-31T23:30:00.123Z and 2026-01-31T23:30:00.123+0530", ""},
		{"2026-01-31T23:30:00.123-2026-02-01T10:00:00", "2026-01-31T23:30:00.123-<2026-02-01T10:00:00>", ""},
		{"At 2026-01-31T23:30:00. Next", "At <2026-01-31T23:30:00>. Next", ""},
		{"10:20:30.5", "10:20:30.5", "%H:%M:%S"},
		{"10:20:30.5", "10:20:30.5", "%T"},
		{"at 2026-01-31T23:30-05, 2026-01-31T23:30+0530, 2026-01-31T23:30Z, 2026-01-31T23:30+02:00", "at <2026-01-31T23:30-05:00>, <2026-01-31T23:30+05:30>, <2026-01-31T23:30Z>, <2026-01-31T23:30+02:00>", ""},
		{"on 2026-01-31 23:30-05 and 2026-01-31 23:30+0530 ok", "on <2026-01-31 23:30-05:00> and <2026-01-31 23:30+05:30> ok", ""},
		{"2026-01-31T23:30Zone 2026-01-31T23:30-05:00:200", "<2026-01-31T23:30>Zone <2026-01-31T23:30-05:00>:200", ""},
		{"2012-01-31-notes a2012-01-31b", "<2012-01-31>-notes a<2012-01-31>b", ""},
		{"2012-01-31-2012-02-01-2012-02-02-04", "<2012-01-31>-<2012-02-01>-2012-02-02-04", ""},
		{"2012-01-31 10:00:00-05: 2012-01-31T10:00:00+0530", "<2012-01-31 10:00:00-05:00>: <2012-01-31T10:00:00+05:30>", ""},
		{"2012-01-31T10:00:00Z 2012-01-31T10:00:00-04:00", "<2012-01-31T10:00:00Z> <2012-01-31T10:00:00-04:00>", ""},
		{"2012-01-31T10:00:00-2012-02-01T10:00:00-05", "<2012-01-31T10:00:00>-<2012-02-01T10:00:00-05:00>", ""},
		{"2012-01-31 10:00:00-30 kg, open 10:00-12, 10:00:00-05", "<2012-01-31 10:00:00>-30 kg, open 10:00-12, 10:00:00-05", ""},
		{"on 2012/01/31 10:00:00-05 ok", "on <2012/01/31 10:00:00-05:00> ok", "%Y/%m/%d %T%Z"},
		{"le  1 mars 2026, 131 mars 2026", "le  <1 mars 2026>, 131 mars 2026", "%d %B %Y"},
		{"2016-12-31T23:59:60", "2016-12-31T23:59:60", ""},
		{"2016-12-31T23:59:60+05:60", "2016-12-31T23:59:60+05:60", "%FT%T%Z"},
		{"2016-12-31T23:59:60-05:61", "2016-12-31T23:59:60-05:61", "%FT%H:%M:%S%Z"},
		{"at:10:00 and 10:00:00 and 9:30", "at:<10:00> and 10:00:00 and <9:30>", "%H:%M"},
		{"3 soon 2026", "3 soon 2026", "%d %B %Y"},
		{"le 1 FÉVR. 2026 ou 1 février 2026", "le <1 FÉVR. 2026> ou 1 février 2026", "%d %b %Y"},
		{"15 2月 2026 mardi 3, Amardi 3", "<15 2月 2026> mardi 3, Amardi 3", "%d %B %Y"},
		{"a mardi 3/2, samardi 3/2, mardi 3/2x", "a <mardi 3/2>, samardi 3/2, <mardi 3/2>x", "%A %d/%m"},
		{"line1:2012-01-31T10:00:00Z x2:2012-01-31 23:00:00-05", "line1:<2012-01-31T10:00:00Z> x2:<2012-01-31 23:00:00-05:00>", ""},
		{"2012-01-31T10:00:00Zone 2012-01-31T10:00:00-05:00:200", "<2012-01-31T10:00:00>Zone <2012-01-31T10:00:00-05:00>:200", ""},
		{"2012-01-31 10:00 amount, 2012-01-31 10:00 am.", "2012-01-31 10:00 amount, <2012-01-31 10:00 am>.", "%F %I:%M %p"},
		{"1 март 2026, 1 мар, 2 мар.", "1 март 2026, <1 мар>, <2 мар>.", "%d %b"},
		{"поСреда 3/2 и Среда 3/2", "поСреда 3/2 и <Среда 3/2>", "%A %d/%m"},
		{"会議は15 2月です", "会議は<15 2月>です", "%d %B"},
		{"1 മാര്\u200dച്ച്, 1 മാര്\u200d", "1 മാര്\u200dച്ച്, <1 മാര്\u200d>", "%d %b"},
		{"会 3月 15, 2月 15", "会 <3月 15>, <2月 15>", "%B %d"},
		{"会 3月 15", "会 < 3月 15>", "%b %d"},
		{"회의 3월 15", "회의 <3월 15>", "%B %d"},
		{"3/2 월요일 3/2 월", "3/2 월요일 <3/2 월>", "%d/%m %a"},
		{"15 Mae 2026, 15 Mae.", "<15 Mae> 2026, <15 Mae>.", "%d %B"},
		{"15 Mae 2026", "<15 Mae > 2026", "%d %b"},
		{"ig. 3/2, igandea 3/2", "<ig. 3/2>, igandea 3/2", "%a %d/%m"},
		{"15 urt 2026, 15 urtarrila 2026, 15 urtx 2026", "<15 urt 2026>, 15 urtarrila 2026, 15 urtx 2026", "%d %b %Y"},
		{"dé máirt 3/2, Dé Máirt 3/2, máirt 3/2", "dé máirt 3/2, Dé Máirt 3/2, <máirt 3/2>", "%a %d/%m"},
		{"3/2 dé máirt, 3/2 Dé Máirt, 3/2 máirt, 3/2 máirtx", "3/2 dé máirt, 3/2 Dé Máirt, <3/2 máirt>, 3/2 máirtx", "%d/%m %a"},
		{"فوق\u200cشنبه 4/2, سه\u200cشنبه 3/2, شنبه 4/2", "فوق\u200cشنبه 4/2, <سه\u200cشنبه 3/2>, <شنبه 4/2>", "%A %d/%m"},
		{"3/2 月曜日 3/2 月", "3/2 月曜日 <3/2 月>", "%d/%m %a"},
		{"%F 2012-01-31", "<%F 2012-01-31>", "%%F %F"},
		{"50% 5%31.01", "50% <5%31.01>", "%m%%%d.%m"},
	} {
		echoText(t)
		var formats []string
		outFormat := "%F"
		if tc.format != "" {
			formats = []string{tc.format}
			if tc.format == "%H:%M" || tc.format == "%H:%M:%S" || tc.format == "%T" {
				outFormat = "%T"
			}
		}
		data := answer(t, run(t, "add-text", []string{write(t, tc.text), "1d"}, map[string]string{"format": outFormat}, formats...))
		if data["text"] != tc.want || data["date_count"] != strings.Count(tc.want, "<") {
			t.Errorf("got %q (count=%v), want %q (count=%d)", data["text"], data["date_count"], tc.want, strings.Count(tc.want, "<"))
		}
	}
}

func TestAddText(t *testing.T) {
	path := write(t, "due 2026-01-31 or 2026-01-31T10:00:00\r\n12026-01-31")
	fake(t, "0.4.11", `[ -n "$probe" ] && { echo 2026-01-31; echo 2026-01-31T10:00:00; exit 0; }; echo one`)
	if v := registry(t).Decide(run(t, "add-text", []string{path, "1h"}, nil)); v != (contract.Verdict{Lead: contract.Runtime, Exit: contract.ExitRuntime}) {
		t.Fatalf("a missing result: %+v", v)
	}
	fake(t, "0.4.11", `[ -n "$probe" ] && { echo 2026-01-31; echo 2026-01-31T10:00:00; exit 0; }; echo 2026-01-31; echo 2026-01-31T11:00:00`)
	out := run(t, "add-text", []string{path, "1h"}, nil)
	data := answer(t, out)
	if data["text"] != "due 2026-01-31 or 2026-01-31T11:00:00\r\n12026-01-31" || data["date_count"] != 2 || data["ignored_count"] != 1 ||
		len(out.Warnings) != 1 || out.Warnings[0].Code != client.CodePartIgnored || !strings.HasPrefix(out.Warnings[0].Message, "1 value lacks ") {
		t.Fatalf("%+v", out)
	}
}

// TestTextWithTimesOnly warns that days change no time.
func TestTextWithTimesOnly(t *testing.T) {
	fake(t, "0.4.11", "echo 10:00:00")
	out := run(t, "add-text", []string{write(t, "At 10:00\n"), "1d"}, nil, "%H:%M")
	if data := answer(t, out); data["text"] != "At 10:00:00\n" || data["ignored_count"] != 1 || len(out.Warnings) != 1 || out.Warnings[0].Code != client.CodePartIgnored {
		t.Fatalf("%+v", out)
	}
}

func TestTextLeapSeconds(t *testing.T) {
	const leap = "2016-12-31T23:59:60"
	const prior = "2016-12-31T23:59:59"
	for _, format := range []string{"%FT%T", "%FT%H:%M:%S"} {
		t.Run(format, func(t *testing.T) {
			echoText(t)
			text := "a " + prior + ", " + leap + "\r\n2016-12-31T23:60:00 2016-12-31T23:59:61"
			want := "a <" + prior + ">, <" + leap + ">\r\n2016-12-31T23:60:00 2016-12-31T23:59:61"
			data := answer(t, run(t, "add-text", []string{write(t, text), "1d"}, map[string]string{"format": "%F"}, format))
			if data["text"] != want || data["date_count"] != 2 || data["ignored_count"] != 0 {
				t.Fatalf("got %+v", data)
			}
			fake(t, "0.4.11", `while read -r line; do echo "${line%?}"; done`)
			path := write(t, "4000-01-01T00:00:00\n"+leap)
			out := run(t, "add-text", []string{path, "-2100y"}, nil, format)
			if v := registry(t).Decide(out); v.Lead != client.CodeOutOfRange || out.Data != nil {
				t.Fatalf("got %+v", out)
			}
		})
	}
}
