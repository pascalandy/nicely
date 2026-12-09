package qpdf

import (
	"bytes"
	"encoding/json"
	"testing"
)

func TestLiveEncryption(t *testing.T) {
	l := newLive(t)
	file := l.write("encrypted.pdf", "--encrypt", "--user-password-file", l.path("user.txt"), "--owner-password-file", l.path("owner.txt"), "--bits", "256", "--accessibility", "y", "--annotate", "n", "--assemble", "n", "--extract", "n", "--form", "n", "--modify-other", "n", "--modify", "none", "--print", "low", "--cleartext-metadata", "--password-mode", "auto")
	permissionData := l.call(0, "qpdf", "pdf", "inspect", "--input", file, "--password-file", l.path("owner.txt"), "--key", "encrypt")
	var permission struct {
		Document struct {
			Encrypt struct {
				Capabilities struct {
					Modify    bool `json:"modify"`
					Extract   bool `json:"extract"`
					PrintHigh bool `json:"printhigh"`
					PrintLow  bool `json:"printlow"`
				} `json:"capabilities"`
			} `json:"encrypt"`
		} `json:"document"`
	}
	if json.Unmarshal(permissionData, &permission) != nil || permission.Document.Encrypt.Capabilities.Modify || permission.Document.Encrypt.Capabilities.Extract || permission.Document.Encrypt.Capabilities.PrintHigh || !permission.Document.Encrypt.Capabilities.PrintLow {
		t.Fatal("encryption permissions did not change")
	}
	for _, password := range []string{"", "user.txt"} {
		args := []string{"qpdf", "pdf", "password", "--input", file}
		if password != "" {
			args = append(args, "--password-file", l.path(password))
		}
		data := l.call(0, args...)
		var status struct {
			Required bool `json:"requires_password"`
		}
		if json.Unmarshal(data, &status) != nil || status.Required != (password == "") {
			t.Fatalf("wrong password status %s", data)
		}
	}
	data := l.call(0, "qpdf", "pdf", "encrypted", "--input", file, "--password-file", l.path("owner.txt"))
	if !bytes.Contains(data, []byte(`"encrypted":true`)) {
		t.Fatalf("not encrypted %s", data)
	}
	keyData := l.call(0, "qpdf", "pdf", "inspect", "--input", file, "--password-file", l.path("owner.txt"), "--show-key")
	var keyAnswer struct {
		Document struct {
			Encrypt struct {
				Parameters struct {
					Key string `json:"key"`
				} `json:"parameters"`
			} `json:"encrypt"`
		} `json:"document"`
	}
	if json.Unmarshal(keyData, &keyAnswer) != nil || len(keyAnswer.Document.Encrypt.Parameters.Key) != 64 {
		t.Fatal("missing inspected encryption key")
	}
	report := l.call(0, "qpdf", "pdf", "encryption", "--input", file, "--password-file", l.path("owner.txt"), "--show-key")
	if !bytes.HasPrefix(report, []byte("R = 6\n")) || !bytes.Contains(report, []byte("Encryption key = "+keyAnswer.Document.Encrypt.Parameters.Key)) {
		t.Fatal("missing encryption-only report or encryption key")
	}
	for _, bits := range []string{"40", "128", "256"} {
		options := []string{"--encrypt", "--user-password-file", l.path("user.txt"), "--owner-password-file", l.path("owner.txt"), "--bits", bits, "--allow-weak-crypto"}
		if bits == "128" {
			options = append(options, "--use-aes", "y", "--force-v4")
		}
		if bits == "256" {
			options = append(options, "--force-r5", "--allow-insecure", "--static-aes-iv")
		}
		crypto := l.write("crypto-"+bits+".pdf", options...)
		data := l.call(0, "qpdf", "pdf", "inspect", "--input", crypto, "--password-file", l.path("owner.txt"), "--key", "encrypt")
		var encrypted struct {
			Document struct {
				Encrypt struct {
					Parameters struct {
						Bits     int    `json:"bits"`
						Method   string `json:"method"`
						Revision int    `json:"R"`
					} `json:"parameters"`
				} `json:"encrypt"`
			} `json:"document"`
		}
		if json.Unmarshal(data, &encrypted) != nil {
			t.Fatal("bad encryption JSON")
		}
		params := encrypted.Document.Encrypt.Parameters
		want := map[string]int{"40": 40, "128": 128, "256": 256}[bits]
		if params.Bits != want || (bits == "128" && params.Method != "AESv2") || (bits == "256" && params.Revision != 5) {
			t.Fatalf("wrong encryption parameters %+v", params)
		}
	}
	args := []string{"qpdf", "pdf", "write", "--input", file, "--password-file", l.path("user.txt"), "--output", l.path("decrypted.pdf"), "--decrypt"}
	l.call(0, append(args, "--dry-run")...)
	l.call(0, args...)
	l.count(l.path("decrypted.pdf"), 3)
	copied := l.write("copied.pdf", "--copy-encryption", file, "--encryption-password-file", l.path("owner.txt"))
	if !bytes.Contains(l.call(0, "qpdf", "pdf", "encrypted", "--input", copied), []byte(`"encrypted":true`)) {
		t.Fatal("copy-encryption left an unencrypted result")
	}
}
