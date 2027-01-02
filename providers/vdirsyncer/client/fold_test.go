package client

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestCalendarFolds(t *testing.T) {
	const prefix = "ATTENDEE;CUTYPE=INDIVIDUAL;ROLE=REQ-PARTICIPANT;PARTSTAT=NEEDS-ACTION;RSVP="
	const value = "TRUE:mailto:alice@example.com"
	for _, tc := range []struct {
		name, property string
		valid          bool
	}{
		{"unfolded", prefix + value, true},
		{"space", prefix + "\r\n " + value, true},
		{"tab", prefix + "\r\n\t" + value, true},
		{"chain", prefix + "\r\n TR\r\n\tUE:mailto:alice@\r\n example.com", true},
		{"lf", prefix + "\n " + value, true},
		{"missing colon", prefix + "\r\n TRUE", false},
		{"orphan", "\r\n " + prefix + value, false},
		{"unbalanced", "BEGIN:VAL\r\n ARM\r\nEND:VEVENT", false},
		{"nul", prefix + "\r\n \x00" + value, false},
		{"invalid UTF-8", prefix + "\r\n \xff" + value, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			item := "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nBEGIN:VEVENT\r\nUID:a\r\n" +
				tc.property + "\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"
			checkItem(t, ".ics", item, tc.valid)
		})
	}
}

func TestCardFolds(t *testing.T) {
	const prefix = "EMAIL;TYPE=INTERNET"
	const value = ":Alex@example.com"
	for _, tc := range []struct {
		name, property string
		valid          bool
	}{
		{"space", prefix + "\r\n " + value, true},
		{"tab", prefix + "\r\n\t" + value, true},
		{"chain", "EMAIL;TY\r\n PE=INTERNET\r\n\t" + value, true},
		{"missing colon", prefix + "\r\n Alex", false},
		{"orphan", "\r\n " + prefix + value, false},
		{"nested", "bEgIn:vCaRd\r\neNd:vCaRd", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			item := "BEGIN:VCARD\r\nVERSION:3.0\r\nFN:Alex\r\n" + tc.property + "\r\nEND:VCARD\r\n"
			checkItem(t, ".vcf", item, tc.valid)
		})
	}
}

func TestComponentCase(t *testing.T) {
	for _, tc := range []struct {
		name, ext, item string
		valid           bool
	}{
		{"card", ".vcf", "beGin:vCard\nFN:Alex\neNd:VCARD", true},
		{"missing card end", ".vcf", "BEGIN:VCARD\nFN:Alex", false},
		{"wrong card end", ".vcf", "BEGIN:VCARD\nFN:Alex\neNd:VCALENDAR", false},
		{"lower event", ".ics", "BEGIN:VCALENDAR\nBEGIN:vevent\nUID:a\nEND:vevent\nEND:VCALENDAR", true},
		{"mixed", ".ics", "Begin:vCalendar\nbEgIn:VeVEnt\nUID:a\neNd:veVENT\nend:VCALENDAR", true},
		{"missing event end", ".ics", "BEGIN:VCALENDAR\nVERSION:2.0\nbegin:VEVENT\nEND:VCALENDAR", false},
		{"wrong event end", ".ics", "BEGIN:VCALENDAR\nbegin:VEVENT\nUID:a\nend:VTODO\nEND:VCALENDAR", false},
		{"invalid name", ".ics", "BEGIN:VCALENDAR\nbegin:V Event\nUID:a\nend:V Event\nEND:VCALENDAR", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checkItem(t, tc.ext, tc.item, tc.valid)
		})
	}
}

func checkItem(t *testing.T, ext, item string, valid bool) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "item"+ext)
	if err := os.WriteFile(path, []byte(item), 0o600); err != nil {
		t.Fatal(err)
	}
	var pair Pair
	if got := pair.validItem(path, ext); got != valid {
		t.Errorf("validItem = %t, want %t", got, valid)
	}
}

func TestSyncUID(t *testing.T) {
	for _, tc := range []struct {
		name, line string
		unsafe     bool
	}{
		{"plain", "UID:common", false},
		{"value", "UID:com\r\n mon", false},
		{"parameters", "UID;VALUE=text:common", false},
		{"space", "UID\r\n :common", true},
		{"tab", "UID\r\n\t:common", true},
		{"split name", "U\r\n ID:common", true},
		{"split parameters", "UID;VALUE=text\r\n :common", true},
		{"lowercase", "uid:common", true},
		{"grouped", "item1.UID:common", true},
		{"quoted colon", `UID;X-LABEL="a:b":common`, true},
		{"empty", "UID:", true},
		{"email", "EMAIL;TYPE=INTERNET\r\n :Alex@example.com", false},
		{"address", "ADR;TYPE=HOME\r\n\t:;;123 Example St;;;;", false},
	} {
		for _, ext := range []string{".vcf", ".ics"} {
			t.Run(tc.name+ext, func(t *testing.T) {
				root := t.TempDir()
				for _, side := range []string{"left", "right"} {
					if err := os.Mkdir(filepath.Join(root, side), 0o700); err != nil {
						t.Fatal(err)
					}
				}
				item := "BEGIN:VCARD\r\nFN:Alex\r\n" + tc.line + "\r\nEND:VCARD\r\n"
				if ext == ".ics" {
					item = "BEGIN:VCALENDAR\r\nBEGIN:VEVENT\r\n" + tc.line + "\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"
				}
				if err := os.WriteFile(filepath.Join(root, "left", "a"+ext), []byte(item), 0o600); err != nil {
					t.Fatal(err)
				}
				if _, err := Inspect(root); err != nil {
					t.Fatal(err)
				}
				var want error
				if tc.unsafe {
					want = ErrUID
				}
				if _, err := inspectFor(root, "sync"); !errors.Is(err, want) {
					t.Fatalf("sync error = %v, want unsafe UID = %t", err, tc.unsafe)
				}
			})
		}
	}
}
