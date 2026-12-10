package qpdf

import (
	"bytes"
	"testing"
)

func TestLiveOwnerPasswordEdges(t *testing.T) {
	l := newLive(t)
	empty := l.file("empty-password.txt", nil)
	for _, row := range []struct{ name, bits, aes string }{{"rc4-40", "40", ""}, {"rc4-128", "128", "n"}, {"aes-128", "128", "y"}} {
		options := []string{"--encrypt", "--bits", row.bits, "--user-password-file", l.path("user.txt"), "--owner-password-file", empty, "--allow-weak-crypto"}
		if row.aes != "" {
			options = append(options, "--use-aes", row.aes)
		}
		file := l.write(row.name+".pdf", options...)
		status := l.call(0, "qpdf", "pdf", "password", "--input", file, "--password-file", l.path("user.txt"))
		if !bytes.Contains(status, []byte(`"requires_password":false`)) {
			t.Fatal("empty owner prevented the user password from opening the PDF")
		}
	}
	accessible := l.write("empty-user.pdf", "--encrypt", "--user-password-file", empty, "--owner-password-file", l.path("owner.txt"))
	encrypted := l.call(0, "qpdf", "pdf", "encrypted", "--input", accessible)
	password := l.call(0, "qpdf", "pdf", "password", "--input", accessible)
	if !bytes.Contains(encrypted, []byte(`"encrypted":true`)) || !bytes.Contains(password, []byte(`"requires_password":false`)) {
		t.Fatal("encryption predicate confused encryption with password requirements")
	}
}

func TestLiveAdvertisedInputs(t *testing.T) {
	l := newLive(t)
	for _, key := range []string{"version", "parameters"} {
		l.failure("USAGE_INVALID", 2, "qpdf", "pdf", "inspect", "--input", l.path("source.pdf"), "--key", key)
	}
	for _, key := range []string{"pages", "pagelabels", "outlines", "acroform", "encrypt", "attachments", "qpdf"} {
		data := l.call(0, "qpdf", "pdf", "inspect", "--input", l.path("source.pdf"), "--key", key)
		if !bytes.Contains(data, []byte(`"`+key+`":`)) || !bytes.Contains(data, []byte(`"version":2`)) {
			t.Fatalf("advertised inspection key %s failed", key)
		}
	}
}

func TestLiveUnsignedInputs(t *testing.T) {
	l := newLive(t)
	zero := l.write("threshold-zero.pdf", "--keep-files-open-threshold", "0")
	l.count(zero, 3)
	max := l.write("unsigned-max.pdf", "--ii-min-bytes", "4294967295", "--oi-min-area", "4294967295", "--oi-min-width", "4294967295", "--oi-min-height", "4294967295", "--keep-files-open-threshold", "4294967295")
	l.count(max, 3)
	for _, flag := range []string{"ii-min-bytes", "oi-min-area", "oi-min-width", "oi-min-height", "keep-files-open-threshold"} {
		l.failure("USAGE_INVALID", 2, "qpdf", "pdf", "write", "--input", l.path("source.pdf"), "--output", l.path("overflow.pdf"), "--"+flag, "4294967296")
	}
	allowed := l.write("weak-flag-alone.pdf", "--allow-weak-crypto")
	l.count(allowed, 3)
}

func TestLiveEmptyAttachmentKey(t *testing.T) {
	l := newLive(t)
	for _, dry := range []bool{true, false} {
		args := []string{"qpdf", "attachment", "extract", "--input", l.path("source.pdf"), "--key", "", "--output", l.path("empty-key.txt")}
		if dry {
			args = append(args, "--dry-run")
		}
		l.failure("USAGE_INVALID", 2, args...)
	}
}
