package todoman

import (
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func invalid(t *testing.T, c provider.Call) {
	t.Helper()
	providertest.Refuses(t, Provider, c, contract.Verdict{Lead: contract.UsageInvalid, Exit: 2}, c.Args[0])
	if _, err := os.Stat(c.Args[1]); !os.IsNotExist(err) {
		t.Fatalf("unexpected output: %v", err)
	}
}

func TestCalendarRefusals(t *testing.T) {
	const task = "BEGIN:VTODO\nUID:b\nEND:VTODO\n"
	const start, end = "BEGIN:VCALENDAR\n", "END:VCALENDAR\n"
	const body = start + task + end
	for _, tc := range []struct{ name, path, content string }{
		{"encoding", "A/b.ics", start + task + "\xff" + end},
		{"no-task", "A/b.ics", start + end},
		{"two-tasks", "A/b.ics", start + task + task + end},
		{"truncated", "A/b.ics", start + task},
		{"filename", "A/-bad.ics", body},
		{"space", "A/b c.ics", body},
		{"auxiliary", "A/note.txt", body},
		{"total", "A/b.ics", start + task + strings.Repeat(" ", (4<<20)-len(body)) + end},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := fixture(t, "exit 1", "")
			if err := os.WriteFile(c.Args[0]+"/"+tc.path, []byte(tc.content), 0o600); err != nil {
				t.Fatal(err)
			}
			invalid(t, c)
		})
	}
	for _, name := range []string{"empty", "too-many", "bad list"} {
		t.Run(name, func(t *testing.T) {
			c := fixture(t, "exit 1", "")
			root := c.Args[0]
			switch name {
			case "empty":
				if err := os.Rename(root+"/A", root+"-saved"); err != nil {
					t.Fatal(err)
				}
			case "too-many":
				for i := range 64 {
					if err := os.Mkdir(fmt.Sprintf("%s/L%d", root, i), 0o700); err != nil {
						t.Fatal(err)
					}
				}
			default:
				if err := os.Mkdir(root+"/"+name, 0o700); err != nil {
					t.Fatal(err)
				}
			}
			c.Path = "todoman flush"
			c.Args = c.Args[:2]
			c.Flags = map[string]string{"force": "true"}
			invalid(t, c)
		})
	}
}

func TestParameterRefusals(t *testing.T) {
	c := fixture(t, "exit 1", "")
	for _, op := range []string{"copy", "move"} {
		c.Path = "todoman " + op
		c.Args = append(c.Args[:3], "A")
		invalid(t, c)
	}
	root := c.Args[0]
	if err := os.Mkdir(root+"/B", 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(root+"/B/a.ics", []byte("BEGIN:VCALENDAR\nBEGIN:VTODO\nUID:b\nEND:VTODO\nEND:VCALENDAR\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	c.Args[3] = "B"
	invalid(t, c)
	for op, key := range map[string]string{"new": "A", "edit": "A/a.ics"} {
		c.Path = "todoman " + op
		for _, pair := range [][2]string{{"-1", "Tea"}, {"10", "Tea"}, {"x", "Tea"}, {"0", "   "}, {"9", "a\x00b"}, {"1", "a\rb"}, {"2", "a\nb"}} {
			c.Args = append(c.Args[:2], key, pair[0], pair[1])
			invalid(t, c)
		}
	}
}
