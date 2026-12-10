package qpdf

import (
	"bytes"
	"encoding/json"
	"testing"
)

func (l live) capabilities(file string) map[string]bool {
	l.t.Helper()
	data := l.call(0, "qpdf", "pdf", "inspect", "--input", file, "--password-file", l.path("owner.txt"), "--key", "encrypt")
	var result struct {
		Document struct {
			Encrypt struct {
				Capabilities map[string]bool `json:"capabilities"`
			} `json:"encrypt"`
		} `json:"document"`
	}
	if json.Unmarshal(data, &result) != nil || result.Document.Encrypt.Capabilities == nil {
		l.t.Fatal("missing capabilities")
	}
	return result.Document.Encrypt.Capabilities
}

func TestLivePermissions(t *testing.T) {
	l := newLive(t)
	for _, row := range []struct{ flag, key string }{{"accessibility", "accessibility"}, {"annotate", "modifyannotations"}, {"assemble", "modifyassembly"}, {"form", "modifyforms"}, {"modify-other", "modifyother"}, {"modify", "modify"}} {
		t.Run(row.flag, func(t *testing.T) {
			l := l
			l.t = t
			value := "n"
			if row.flag == "modify" {
				value = "none"
			}
			file := l.write("permission-"+row.flag+".pdf", "--encrypt", "--bits", "128", "--use-aes", "n", "--allow-weak-crypto", "--user-password-file", l.path("user.txt"), "--owner-password-file", l.path("owner.txt"), "--"+row.flag, value)
			caps := l.capabilities(file)
			allowed, ok := caps[row.key]
			if !ok || allowed {
				t.Fatalf("permission %s was not restricted: %v", row.flag, caps)
			}
		})
	}
	file := l.write("metadata-clear.pdf", "--encrypt", "--cleartext-metadata", "--user-password-file", l.path("user.txt"), "--owner-password-file", l.path("owner.txt"))
	if !bytes.Contains(l.body(file), []byte("/EncryptMetadata false")) {
		t.Fatal("cleartext metadata flag was lost")
	}
	empty := l.file("empty-owner.txt", nil)
	args := []string{"qpdf", "pdf", "write", "--input", l.path("source.pdf"), "--output", l.path("insecure.pdf"), "--encrypt", "--user-password-file", l.path("user.txt"), "--owner-password-file", empty}
	l.failure("QPDF_FAILED", 1, args...)
	l.call(0, append(args, "--allow-insecure", "--dry-run")...)
	l.call(0, append(args, "--allow-insecure")...)
	data := l.call(0, "qpdf", "pdf", "password", "--input", l.path("insecure.pdf"), "--password-file", l.path("user.txt"))
	if !bytes.Contains(data, []byte(`"requires_password":false`)) {
		t.Fatal("allow-insecure did not publish readable encryption")
	}
	options := []string{"--encrypt", "--bits", "128", "--use-aes", "y", "--user-password-file", l.path("user.txt"), "--owner-password-file", l.path("owner.txt"), "--static-id", "--static-aes-iv"}
	first := l.write("static-first.pdf", options...)
	second := l.write("static-second.pdf", options...)
	if !bytes.Equal(l.body(first), l.body(second)) {
		t.Fatal("static AES IV and ID did not reproduce identical ciphertext")
	}
	forced := l.write("force-v4.pdf", "--encrypt", "--bits", "128", "--use-aes", "n", "--force-v4", "--allow-weak-crypto", "--user-password-file", l.path("user.txt"), "--owner-password-file", l.path("owner.txt"))
	parameters := l.call(0, "qpdf", "pdf", "inspect", "--input", forced, "--password-file", l.path("owner.txt"), "--key", "encrypt")
	var version struct {
		Document struct {
			Encrypt struct {
				Parameters struct {
					V      int    `json:"V"`
					Method string `json:"method"`
				} `json:"parameters"`
			} `json:"encrypt"`
		} `json:"document"`
	}
	if json.Unmarshal(parameters, &version) != nil || version.Document.Encrypt.Parameters.V != 4 || version.Document.Encrypt.Parameters.Method != "RC4" {
		t.Fatal("force-v4 did not select V4 with RC4")
	}
}
