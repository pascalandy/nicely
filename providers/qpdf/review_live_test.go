package qpdf

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"os"
	"testing"
)

func TestLiveReviewRegression(t *testing.T) {
	l := newLive(t)
	t.Run("indirect-objects-with-attachments", func(t *testing.T) {
		l := l
		l.t = t
		rows := l.jsonFile("dates.json", []map[string]string{{"file": l.path("payload.txt"), "key": "fixture", "creationdate": "D:20260101000000Z", "moddate": "D:20260102000000Z"}})
		attached := l.write("indirect.pdf", "--qdf", "--attachments-file", rows)
		data := l.call(0, "qpdf", "pdf", "inspect", "--input", attached, "--key", "attachments")
		if !bytes.Contains(data, []byte("2026-01-02T00:00:00Z")) {
			t.Fatal("indirect values broke attachment dates")
		}
		args := []string{"qpdf", "pdf", "write", "--input", attached, "--output", l.path("indirect.json"), "--export-json", "--json-key", "attachments"}
		l.call(0, append(args, "--dry-run")...)
		l.call(0, args...)
	})
	t.Run("encrypted-schema", func(t *testing.T) {
		l := l
		l.t = t
		locked := l.write("encrypted-status.pdf", "--encrypt", "--user-password-file", l.path("user.txt"), "--owner-password-file", l.path("owner.txt"))
		data := l.call(0, "qpdf", "pdf", "encrypted", "--input", locked)
		var value map[string]json.RawMessage
		if json.Unmarshal(data, &value) != nil || string(value["encrypted"]) != "true" {
			t.Fatal("encrypted status lost")
		}
		if _, ok := value["requires_password"]; ok {
			t.Fatal("encrypted status claims an unmeasured password requirement")
		}
	})
	t.Run("dependent-inputs", func(t *testing.T) {
		l := l
		l.t = t
		for _, options := range [][]string{{"--user-password-file", l.path("user.txt")}, {"--print", "none"}, {"--collate", "1"}, {"--prefix", "copy-"}, {"--replace", "--force"}, {"--encryption-password-file", l.path("owner.txt")}, {"--json-key", "pages"}} {
			args := append([]string{"qpdf", "pdf", "write", "--input", l.path("source.pdf"), "--output", l.path("dependent.pdf")}, options...)
			l.failure("USAGE_INVALID", 2, args...)
		}
	})
	t.Run("hex-password-check", func(t *testing.T) {
		l := l
		l.t = t
		encoded := l.file("hex-owner.txt", []byte(hex.EncodeToString([]byte("ncly-test-owner"))))
		user := l.file("hex-user.txt", []byte(hex.EncodeToString([]byte("ncly-test-user"))))
		locked := l.write("hex-password.pdf", "--encrypt", "--password-mode", "hex-bytes", "--user-password-file", user, "--owner-password-file", encoded)
		data := l.call(0, "qpdf", "pdf", "inspect", "--input", locked, "--password-file", l.path("owner.txt"), "--key", "encrypt", "--show-key")
		var result struct {
			Document struct {
				Encrypt struct {
					Parameters struct {
						Key string `json:"key"`
					} `json:"parameters"`
				} `json:"encrypt"`
			} `json:"document"`
		}
		if json.Unmarshal(data, &result) != nil || len(result.Document.Encrypt.Parameters.Key) != 64 {
			t.Fatal("missing encryption key")
		}
		key := l.file("output-key.txt", []byte(result.Document.Encrypt.Parameters.Key))
		args := []string{"qpdf", "pdf", "write", "--input", locked, "--output", l.path("hex-rotated.pdf"), "--password-file", key, "--password-is-hex-key", "--rotate", "+90"}
		l.call(0, append(args, "--dry-run")...)
		l.call(0, args...)
	})
	t.Run("write-diagnostics", func(t *testing.T) {
		l := l
		l.t = t
		args := []string{"qpdf", "pdf", "write", "--input", l.path("source.pdf"), "--output", l.path("diagnostics.pdf"), "--tool-verbose", "--progress", "--report-memory-usage"}
		l.call(0, append(args, "--dry-run")...)
		data := l.call(0, args...)
		var result struct {
			Diagnostics string `json:"diagnostics"`
		}
		if json.Unmarshal(data, &result) != nil || !bytes.Contains([]byte(result.Diagnostics), []byte("write progress:")) || !bytes.Contains([]byte(result.Diagnostics), []byte("memory")) || !bytes.Contains([]byte(result.Diagnostics), []byte("wrote file")) {
			t.Fatalf("missing diagnostics %s", data)
		}
	})
	t.Run("existing-directory", func(t *testing.T) {
		l := l
		l.t = t
		if err := os.Mkdir(l.path("existing"), 0o700); err != nil {
			t.Fatal(err)
		}
		l.failure("USAGE_INVALID", 2, "qpdf", "pdf", "write", "--input", l.path("source.pdf"), "--output-dir", l.path("existing"), "--split-pages", "1", "--force")
	})
}

func (l live) failure(code string, exit int, args ...string) []byte {
	l.t.Helper()
	data := l.call(exit, args...)
	lines := bytes.Split(bytes.TrimSpace(data), []byte("\n"))
	var answer struct {
		Errors []struct {
			Code string `json:"code"`
		} `json:"errors"`
	}
	if json.Unmarshal(lines[len(lines)-1], &answer) != nil || len(answer.Errors) != 1 || answer.Errors[0].Code != code {
		l.t.Fatalf("expected %s: %s", code, data)
	}
	return data
}
