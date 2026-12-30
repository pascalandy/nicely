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

func TestCardLineEndings(t *testing.T) {
	validLF := "BEGIN:VCARD\nVERSION:3.0\nFN:Alice\nEND:VCARD\n"
	validCRLF := "BEGIN:VCARD\r\nVERSION:3.0\r\nFN:Alice\r\nEND:VCARD\r\n"
	bareCR := "BEGIN:VCARD\nVERSION:3.0\rFN:Alice\nEND:VCARD\n"
	if !card([]byte(validLF)) || !card([]byte(validCRLF)) {
		t.Fatal("expected valid LF and CRLF vCards to pass")
	}
	if card([]byte(bareCR)) {
		t.Fatal("expected bare CR in vCard to be rejected")
	}
}

func TestStderrTable(t *testing.T) {
	for _, tc := range []struct {
		path   string
		exit   int
		stderr string
		want   bool
	}{
		{"khard list", 1, "The path missing to the address book Local is not a directory\n", true},
		{"khard new", 1, "You must either enter a name or an organisation\n", true},
		{"khard list", 1, "You must either enter a name or an organisation\n", false},
		{"khard show", 1, "Error: Could not parse file /tmp/broken.vcf\n", true},
		{"khard list", 3, "Error in config file: Invalid line\n", true},
		{"khard list", 2, "unexpected failure\n", false},
	} {
		if got := isInvalidStderr(tc.path, tc.exit, []byte(tc.stderr)); got != tc.want {
			t.Fatalf("%s exit=%d: got %v, want %v", tc.path, tc.exit, got, tc.want)
		}
	}
}
