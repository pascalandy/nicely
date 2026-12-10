package qpdf

import (
	"bytes"
	"encoding/hex"
	"strconv"
	"testing"
)

func TestLiveTuningStaticAESIV(t *testing.T) {
	r := newLiveRun(t)
	pdf := r.pdf(t)
	user, owner := r.passwords(t)
	for _, bits := range []int{128, 256} {
		t.Run(strconv.Itoa(bits), func(t *testing.T) {
			flags := []string{
				"--static-id", "--bits=" + strconv.Itoa(bits),
				liveFlag("user-password-file", user), liveFlag("owner-password-file", owner),
			}
			method := "AESv3"
			if bits == 128 {
				flags = append(flags, "--use-aes=y")
				method = "AESv2"
			}
			name := strconv.Itoa(bits)
			first, second, control := r.path(name+"-first.pdf"), r.path(name+"-second.pdf"), r.path(name+"-control.pdf")
			r.write(t, "encrypt", pdf, first, append(flags, "--static-aes-iv")...)
			r.write(t, "encrypt", pdf, second, append(flags, "--static-aes-iv")...)
			r.write(t, "encrypt", pdf, control, flags...)
			liveEqual(t, r.encryption(t, first, liveFlag("password-file", user)).StreamMethod, method)
			a, b := liveReadFile(t, first), liveReadFile(t, second)
			const wantIV = "0e1c2a38465462707e8c9aa8b6c4d2e0"
			liveEqual(t, liveEncryptedStreamIV(t, a), wantIV)
			liveEqual(t, liveEncryptedStreamIV(t, b), wantIV) // job: tuning-static-aes-iv
			if liveEncryptedStreamIV(t, liveReadFile(t, control)) == wantIV {
				t.Fatal("control unexpectedly uses qpdf's fixed IV")
			}
			// AES-256 also randomizes the encryption key and password salts.
			liveEqual(t, bytes.Equal(a, b), bits == 128)
		})
	}
}

func liveEncryptedStreamIV(t *testing.T, pdf []byte) string {
	t.Helper()
	_, stream, found := bytes.Cut(pdf, []byte("\nstream\n"))
	if !found || len(stream) < 16 {
		t.Fatal("encrypted PDF lacks an AES stream prefix")
	}
	return hex.EncodeToString(stream[:16])
}

func TestLiveLinearizePass1(t *testing.T) {
	r := newLiveRun(t)
	pdf, out, pass1 := r.pdf(t), r.path("linearized.pdf"), r.path("pass1.pdf")
	old := []byte("keep until confirmed")
	liveWriteFile(t, pass1, old)
	flag := liveFlag("pass1-output", pass1)
	plan := liveDecode[struct {
		Pass1        string `json:"pass1_output"`
		Confirmation bool   `json:"confirmation_required"`
	}](t, r.qpdf(t, "linearize", pdf, out, flag, "--dry-run"))
	liveEqual(t, plan.Pass1, pass1)
	liveEqual(t, plan.Confirmation, true)
	r.fail(t, "CONFIRMATION_REQUIRED", 2, "linearize", pdf, out, flag)
	liveEqual(t, string(liveReadFile(t, pass1)), string(old))
	got := liveDecode[struct {
		Output string
		Pass1  string `json:"pass1_output"`
	}](t, r.qpdf(t, "linearize", pdf, out, flag, "--force"))
	liveEqual(t, got.Pass1, pass1)
	liveEqual(t, got.Output, out)
	draft := liveReadFile(t, pass1)
	if !bytes.HasPrefix(draft, []byte("%PDF-")) || !bytes.Contains(draft, []byte("\n%%EOF\n% hint_offset=")) { // job: linearize-pass1
		t.Fatal("first pass lacks qpdf's PDF header, trailer, or debugging offsets")
	}
	liveEqual(t, r.pageCount(t, out), 3)
	check := r.check(t, out)
	if check.Linearized == nil || !*check.Linearized || len(check.Warnings) != 0 {
		t.Fatal("final output is not a valid linearized PDF")
	}
}
