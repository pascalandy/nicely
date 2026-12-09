package qpdf

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/pascalandy/nicely/sdk/provider"
)

func TestProvider(t *testing.T) {
	if err := provider.Check(Provider); err != nil {
		t.Fatal(err)
	}
}

type live struct {
	dir string
	bin string
	env []string
	t   *testing.T
}

var liveInstall struct {
	sync.Once
	dir, bin string
	err      error
}

func TestMain(m *testing.M) {
	code := m.Run()
	if liveInstall.dir != "" {
		if err := os.RemoveAll(liveInstall.dir); err != nil {
			fmt.Fprintln(os.Stderr, err)
			code = 1
		}
	}
	os.Exit(code)
}

func installLive(target string) {
	liveInstall.dir, liveInstall.err = os.MkdirTemp(target, "ncly-qpdf-install-")
	if liveInstall.err != nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	env := append(os.Environ(), "XDG_DATA_HOME="+liveInstall.dir, "XDG_BIN_HOME="+filepath.Join(liveInstall.dir, "bin"))
	cmd := exec.CommandContext(ctx, "just", "install", "ncly", "qpdf")
	cmd.Dir = "../.."
	cmd.Env = env
	out, err := cmd.CombinedOutput()
	if err != nil {
		liveInstall.err = fmt.Errorf("install: %w: %s", err, out)
		return
	}
	liveInstall.bin = filepath.Join(liveInstall.dir, "bin", "ncly")
}

func newLive(t *testing.T) live {
	t.Helper()
	target := os.Getenv("NCLY_TEST_TARGET")
	if target == "" {
		t.Skip("NCLY_TEST_TARGET is not set")
	}
	liveInstall.Do(func() { installLive(target) })
	if liveInstall.err != nil {
		t.Fatal(liveInstall.err)
	}
	dir, err := os.MkdirTemp(target, "ncly-qpdf-live-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.RemoveAll(dir); err != nil {
			t.Error(err)
		}
	})
	env := append(os.Environ(), "NCLY_NO_INPUT=1", "NCLY_JSON=1", "XDG_DATA_HOME="+liveInstall.dir, "XDG_CONFIG_HOME="+dir, "XDG_STATE_HOME="+dir, "NCLY_CONFIG=")
	l := live{dir: dir, bin: liveInstall.bin, env: env, t: t}
	l.file("source.pdf", fixturePDF())
	l.file("user.txt", []byte("ncly-test-user\n"))
	l.file("owner.txt", []byte("ncly-test-owner\n"))
	l.file("payload.txt", []byte("ncly-qpdf attachment\n"))
	return l
}

func (l live) file(name string, data []byte) string {
	l.t.Helper()
	path := filepath.Join(l.dir, name)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		l.t.Fatal(err)
	}
	return path
}
func (l live) path(name string) string { return filepath.Join(l.dir, name) }
func (l live) jsonFile(name string, value any) string {
	l.t.Helper()
	data, err := json.Marshal(value)
	if err != nil {
		l.t.Fatal(err)
	}
	return l.file(name, data)
}

func (l live) call(exit int, words ...string) []byte {
	l.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, l.bin, append(words, "--json")...)
	cmd.Env = l.env
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	actual := 0
	if err != nil {
		var end *exec.ExitError
		if errors.As(err, &end) {
			actual = end.ExitCode()
		} else {
			l.t.Fatal(err)
		}
	}
	if actual != exit {
		l.t.Fatalf("ncly %v: exit %d, expected %d\nstdout %s\nstderr %s", words, actual, exit, stdout.Bytes(), stderr.Bytes())
	}
	if exit != 0 {
		if stdout.Len() != 0 {
			l.t.Fatal("failure wrote stdout")
		}
		return stderr.Bytes()
	}
	return stdout.Bytes()
}

func (l live) write(output string, options ...string) string {
	l.t.Helper()
	dest := l.path(output)
	args := []string{"qpdf", "pdf", "write", "--input", l.path("source.pdf"), "--output", dest}
	args = append(args, options...)
	l.call(0, append(args, "--dry-run")...)
	if _, err := os.Stat(dest); !os.IsNotExist(err) {
		l.t.Fatalf("dry run created %s", dest)
	}
	data := l.call(0, args...)
	var result struct {
		Output  string `json:"output"`
		Changed bool   `json:"changed"`
	}
	if err := json.Unmarshal(data, &result); err != nil || result.Output != dest || !result.Changed {
		l.t.Fatalf("bad publication: %s", data)
	}
	return dest
}

func (l live) count(file string, want int) {
	l.t.Helper()
	data := l.call(0, "qpdf", "pdf", "count", "--input", file)
	var result struct {
		Pages int `json:"pages"`
	}
	if err := json.Unmarshal(data, &result); err != nil || result.Pages != want {
		l.t.Fatalf("count: %s, want %d", data, want)
	}
}

// fixturePDF is independent PDF syntax with three pages, metadata, and content streams.
func fixturePDF() []byte {
	objects := []string{
		"<< /Type /Catalog /Pages 2 0 R /Metadata 10 0 R /PageLabels << /Nums [0 << /S /D >>] >> /AcroForm << /Fields [12 0 R 18 0 R] /DA (/Helv 12 Tf 0 g) /DR << /Font << /Helv 14 0 R >> >> >> /StructTreeRoot 13 0 R /Perms << /DocMDP 19 0 R >> >>",
		"<< /Type /Pages /Kids [3 0 R 4 0 R 5 0 R] /Count 3 >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 200 300] /Resources << >> /Rotate 90 /Contents [6 0 R 7 0 R] /Annots [12 0 R 15 0 R] >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 200 300] /Resources << /XObject << /Im1 17 0 R >> >> /Contents 8 0 R >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 200 300] /Resources << >> /Contents 9 0 R >>",
		"<< /Length 400 >>\nstream\n" + string(bytes.Repeat([]byte("q\nQ\n"), 100)) + "endstream", pdfStream("q\nBI /W 1 /H 1 /CS /RGB /BPC 8 ID \xff\x00\x00 EI\nQ\n", ""),
		pdfStream("q\n50 0 0 50 0 0 cm\n/Im1 Do\nQ\n", ""), "<< /Length 4 >>\nstream\nq\nQ\nendstream",
		"<< /Type /Metadata /Subtype /XML /Length 4 >>\nstream\n<x/>\nendstream",
		"<< /Title (ncly-qpdf-fixture) /Author (fixture) >>",
		"<< /FT /Tx /T (fixture) /V (Hello) /Type /Annot /Subtype /Widget /Rect [10 10 100 30] /P 3 0 R /F 4 >>",
		"<< /Type /StructTreeRoot /K [] >>",
		"<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>",
		"<< /Type /Annot /Subtype /Square /Rect [10 10 30 30] /F 4 /AP << /N 16 0 R >> >>",
		pdfStream("1 0 0 rg 0 0 20 20 re f\n", "/Type /XObject /Subtype /Form /BBox [0 0 20 20] /Resources << >>"),
		pdfStream(string(bytes.Repeat([]byte{180, 30, 20}, 2500)), "/Type /XObject /Subtype /Image /Width 50 /Height 50 /ColorSpace /DeviceRGB /BitsPerComponent 8"),
		"<< /FT /Sig /T (signature) /V 19 0 R /Type /Annot /Subtype /Widget /Rect [0 0 0 0] /P 3 0 R >>",
		"<< /Type /Sig /Filter /Adobe.PPKLite /SubFilter /adbe.pkcs7.detached /ByteRange [0 0 0 0] /Contents <> >>",
	}
	var out bytes.Buffer
	out.WriteString("%PDF-1.7\n")
	offsets := []int{0}
	for i, object := range objects {
		offsets = append(offsets, out.Len())
		fmt.Fprintf(&out, "%d 0 obj\n%s\nendobj\n", i+1, object)
	}
	xref := out.Len()
	fmt.Fprintf(&out, "xref\n0 %d\n0000000000 65535 f \n", len(offsets))
	for _, offset := range offsets[1:] {
		fmt.Fprintf(&out, "%010d 00000 n \n", offset)
	}
	fmt.Fprintf(&out, "trailer\n<< /Size %d /Root 1 0 R /Info 11 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(offsets), xref)
	return out.Bytes()
}

func pdfStream(data, dictionary string) string {
	return fmt.Sprintf("<< %s /Length %d >>\nstream\n%sendstream", dictionary, len(data), data)
}
