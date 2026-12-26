package pdfgrep

import (
	"os"
	"os/exec"
	"testing"
)

// TestLiveFolderLinks needs links, which a fixture of just distill verify cannot be.
func TestLiveFolderLinks(t *testing.T) {
	if os.Getenv("NCLY_DISTILL_LIVE") != "1" {
		t.Skip("set NCLY_DISTILL_LIVE=1 to run the real pdfgrep")
	}
	if _, err := exec.LookPath("pdfgrep"); err != nil {
		t.Fatal(err)
	}
	t.Chdir(t.TempDir())
	const page = "%PDF-1.4\n1 0 obj\n<< /Type /Catalog /Pages 2 0 R >>\nendobj\n2 0 obj\n<< /Type /Pages /Count 1 /Kids [3 0 R] >>\nendobj\n3 0 obj\n<< /Type /Page /Parent 2 0 R /MediaBox [0 0 200 200] /Contents 4 0 R /Resources << /Font << /F 5 0 R >> >> >>\nendobj\n4 0 obj\n<< /Length 37 >>\nstream\nBT /F 12 Tf 20 100 Td (alpha) Tj ET  \nendstream\nendobj\n5 0 obj\n<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>\nendobj\ntrailer\n<< /Root 1 0 R /Size 6 >>\n%%EOF\n"
	for _, folder := range []string{"far", "docs"} {
		if err := os.Mkdir(folder, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile("far/a.pdf", []byte(page), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("../far", "docs/link"); err != nil {
		t.Fatal(err)
	}
	for folder, count := range map[string]int{"far": 1, "docs": 0, "docs/link": 1} {
		if _, data := run(t, newCall(t, "count", flags{"recursive": "true"}, nil, "alpha", folder)); data["count"] != count {
			t.Errorf("%s: %v", folder, data)
		}
	}
}
