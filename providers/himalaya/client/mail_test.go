package client

import (
	"os"
	"testing"
)

func TestMailboxStructure(t *testing.T) {
	const sep = "From test@example.com Wed Dec 23 00:00:00 2026\n"
	const msg = "Subject: Test\n\nHello\n"
	const multi = "Content-Type: multipart/mixed; boundary=x\n\n--x\n" + msg
	file := t.TempDir() + "/inbox"
	for _, tc := range []struct {
		text string
		ok   bool
	}{
		{"", true},
		{"broken\n", false},
		{sep, false},
		{sep + msg, true},
		{sep + msg + sep + "Subject: cut", false},
		{sep + multi, false},
		{sep + multi + "--x--\n", true},
	} {
		if err := os.WriteFile(file, []byte(tc.text), 0o600); err != nil {
			t.Fatal(err)
		}
		if validMail(file, true) != tc.ok {
			t.Errorf("%q", tc.text)
		}
	}
}

func TestEmptyAttachment(t *testing.T) {
	r := Request{}
	r.output.Path = t.TempDir() + "/empty"
	if err := r.publish(nil); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(r.output.Path); err != nil || info.Size() != 0 {
		t.Fatal(info, err)
	}
	if err := r.publish(nil); err == nil {
		t.Fatal("reused destination")
	}
}
