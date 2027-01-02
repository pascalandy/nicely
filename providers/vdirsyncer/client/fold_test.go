package client

import (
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
			path := filepath.Join(t.TempDir(), "event.ics")
			item := "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nBEGIN:VEVENT\r\nUID:a\r\n" +
				tc.property + "\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"
			if err := os.WriteFile(path, []byte(item), 0o600); err != nil {
				t.Fatal(err)
			}
			if got := validItem(path, ".ics"); got != tc.valid {
				t.Errorf("validItem = %t, want %t", got, tc.valid)
			}
		})
	}
}
