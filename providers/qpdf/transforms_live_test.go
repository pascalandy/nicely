package qpdf

import (
	"bytes"
	"encoding/json"
	"os"
	"testing"
)

func TestLiveTransforms(t *testing.T) {
	if os.Getenv("NCLY_TEST_TARGET") == "" {
		t.Skip("NCLY_TEST_TARGET is not set")
	}
	for _, row := range []struct {
		name     string
		options  []string
		contains string
	}{
		{"rewrite", nil, ""},
		{"coalesce-contents", []string{"--coalesce-contents"}, ""},
		{"externalize-inline-images", []string{"--externalize-inline-images", "--ii-min-bytes", "0"}, "/Width 1"},
		{"flatten-annotations", []string{"--flatten-annotations", "all"}, ""},
		{"flatten-rotation", []string{"--flatten-rotation"}, ""},
		{"images", []string{"--optimize-images", "--jpeg-quality", "50", "--oi-min-area", "0", "--oi-min-height", "0", "--oi-min-width", "0", "--keep-inline-images"}, "/DCTDecode"},
		{"normalize-content", []string{"--normalize-content", "y"}, "q\nQ\n"},
		{"remove-acroform", []string{"--remove-acroform", "--force"}, ""},
		{"remove-info", []string{"--remove-info", "--force"}, ""},
		{"remove-metadata", []string{"--remove-metadata", "--force"}, ""},
		{"remove-page-labels", []string{"--remove-page-labels", "--force"}, ""},
		{"remove-structure", []string{"--remove-structure", "--force"}, ""},
		{"remove-restrictions", []string{"--remove-restrictions", "--force"}, ""},
	} {
		t.Run(row.name, func(t *testing.T) {
			l := newLive(t)
			file := l.write("result.pdf", row.options...)
			l.count(file, 3)
			body, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			if row.contains != "" && !bytes.Contains(body, []byte(row.contains)) {
				t.Fatalf("missing expected PDF structure %s", row.contains)
			}
			for name, removed := range map[string]string{"remove-restrictions": "/Perms", "flatten-annotations": "/Subtype /Square", "remove-acroform": "/AcroForm", "remove-structure": "/StructTreeRoot", "remove-info": "/Title", "remove-metadata": "/Metadata", "remove-page-labels": "/PageLabels", "flatten-rotation": "/Rotate", "coalesce-contents": "/Contents ["} {
				if row.name == name && bytes.Contains(body, []byte(removed)) {
					t.Fatalf("transformation retained %s", removed)
				}
			}
		})
	}
}

func TestLiveEmptyAndInPlace(t *testing.T) {
	l := newLive(t)
	args := []string{"qpdf", "pdf", "write", "--empty", "--output", l.path("empty.pdf")}
	l.call(0, append(args, "--dry-run")...)
	l.call(0, args...)
	l.count(l.path("empty.pdf"), 0)
	source := l.path("source.pdf")
	args = []string{"qpdf", "pdf", "write", "--input", source, "--output", source, "--replace-input", "--force", "--linearize"}
	l.call(0, append(args, "--dry-run")...)
	l.call(0, args...)
	l.count(source, 3)
	text := l.call(0, "qpdf", "pdf", "linearization", "--input", source)
	if !bytes.Contains(text, []byte("no linearization errors")) {
		t.Fatalf("not linearized %s", text)
	}
}

func TestLiveLinearizationPass(t *testing.T) {
	l := newLive(t)
	args := []string{"qpdf", "pdf", "write", "--input", l.path("source.pdf"), "--output-dir", l.path("debug"), "--linearize", "--linearize-pass1"}
	l.call(0, append(args, "--dry-run")...)
	l.call(0, args...)
	data, err := os.ReadFile(l.path("debug/pass1.pdf"))
	if err != nil || len(data) == 0 {
		t.Fatalf("missing pass1 %v", err)
	}
	l.count(l.path("debug/document.pdf"), 3)
	args = []string{"qpdf", "pdf", "write", "--input", l.path("source.pdf"), "--output-dir", l.path("split-debug"), "--split-pages", "1", "--linearize", "--linearize-pass1"}
	l.call(0, append(args, "--dry-run")...)
	l.call(0, args...)
	if len(l.body(l.path("split-debug/pass1.pdf"))) == 0 {
		t.Fatal("split pass-one diagnostic was lost")
	}
}

func TestLiveHexKey(t *testing.T) {
	l := newLive(t)
	file := l.write("encrypted.pdf", "--encrypt", "--user-password-file", l.path("user.txt"), "--owner-password-file", l.path("owner.txt"))
	data := l.call(0, "qpdf", "pdf", "inspect", "--input", file, "--password-file", l.path("owner.txt"), "--show-key")
	var answer struct {
		Document struct {
			Encrypt struct {
				Parameters struct {
					Key string `json:"key"`
				} `json:"parameters"`
			} `json:"encrypt"`
		} `json:"document"`
	}
	if json.Unmarshal(data, &answer) != nil || len(answer.Document.Encrypt.Parameters.Key) != 64 {
		t.Fatal("missing AES-256 key")
	}
	key := l.file("key.txt", []byte(answer.Document.Encrypt.Parameters.Key+"\n"))
	args := []string{"qpdf", "pdf", "write", "--input", file, "--password-file", key, "--password-is-hex-key", "--decrypt", "--output", l.path("decoded.pdf")}
	l.call(0, append(args, "--dry-run")...)
	l.call(0, args...)
	l.count(l.path("decoded.pdf"), 3)
}
