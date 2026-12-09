package qpdf

import (
	"bytes"
	"encoding/json"
	"testing"
)

func TestLiveRecoveryControls(t *testing.T) {
	l := newLive(t)
	damaged := l.file("xref-damaged.pdf", bytes.Replace(fixturePDF(), []byte("startxref\n"), []byte("startxref\n999999"), 1))
	l.failure("QPDF_FAILED", 1, "qpdf", "pdf", "write", "--input", damaged, "--output", l.path("unrecovered.pdf"), "--suppress-recovery", "--warning-exit-0")
	streams := l.write("xref-streams.pdf", "--object-streams", "generate")
	l.failure("QPDF_FAILED", 1, "qpdf", "pdf", "write", "--input", streams, "--output", l.path("ignore-xref.pdf"), "--ignore-xref-streams", "--warning-exit-0")
	recoveredXref := l.write("traditional-xref.pdf", "--ignore-xref-streams")
	l.count(recoveredXref, 3)
	args := []string{"qpdf", "pdf", "write", "--input", damaged, "--output", l.path("warned.pdf"), "--warning-exit-0"}
	warned := l.call(0, args...)
	quiet := l.call(0, append(args[:len(args):len(args)], "--no-warn", "--force")...)
	var a, b struct {
		Diagnostics string `json:"diagnostics"`
	}
	if json.Unmarshal(warned, &a) != nil || json.Unmarshal(quiet, &b) != nil || a.Diagnostics == "" || b.Diagnostics != "" {
		t.Fatal("no-warn did not suppress warning diagnostics")
	}
	latin := l.file("latin.txt", []byte{0xe9})
	unicode := l.file("unicode.txt", []byte("é"))
	encrypted := l.write("legacy-encoding.pdf", "--encrypt", "--bits", "128", "--use-aes", "n", "--allow-weak-crypto", "--password-mode", "bytes", "--user-password-file", latin, "--owner-password-file", l.path("owner.txt"))
	recovered := l.from(encrypted, "password-recovered.pdf", "--password-file", unicode, "--decrypt")
	l.count(recovered, 3)
	l.failure("QPDF_PASSWORD_REJECTED", 1, "qpdf", "pdf", "write", "--input", encrypted, "--output", l.path("password-unrecovered.pdf"), "--password-file", unicode, "--suppress-password-recovery", "--decrypt")
}
