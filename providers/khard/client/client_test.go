package client

import "testing"

func TestViews(t *testing.T) {
	for _, op := range []string{"show", "yaml", "template", "pretty"} {
		if validView(op, "BEGIN:VCARD\nVERSION:3.0\nFN:Ada\n") {
			t.Fatal(op)
		}
	}
	for _, op := range []string{"phone", "email", "birthdays", "postaddress", "filename", "list", "addressbooks"} {
		if report(op, "truncated") {
			t.Fatal(op)
		}
	}
}

func TestUnsafeIdentifier(t *testing.T) {
	for _, v := range []string{"UID:../outside", "UID:/absolute", "UID:a\nUID:b", "UID:a\n /path", "UID:a\nitem.UID:b", "UID;ENCODING=b:test"} {
		if identifier(v) != "" {
			t.Fatal(v)
		}
	}
}
