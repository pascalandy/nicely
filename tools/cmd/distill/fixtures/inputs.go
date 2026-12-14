package fixtures

import (
	"bytes"
	"fmt"
	"image"
	"image/jpeg"
	"net/http"
)

const (
	Version   = 1
	List      = `[{"id":2},{"id":7}]`
	Truncated = `[{"id":2},{"id":`
	Text      = "red sun\nblue star\nblue moon\n"
)

// Service serves the two pages and independent HTTP failures on the grader's loopback server.
func Service(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	body := `{}`
	switch r.URL.Path {
	case "/page/1":
		body = `{"items":["oak"],"next":"/page/2"}`
	case "/page/2":
		body = `{"items":["elm"],"next":null}`
	case "/auth":
		w.WriteHeader(http.StatusUnauthorized)
	case "/limited":
		w.WriteHeader(http.StatusTooManyRequests)
	default:
		w.WriteHeader(http.StatusNotFound)
	}
	if _, err := fmt.Fprint(w, body); err != nil {
		panic(http.ErrAbortHandler)
	}
}

func JPEG() ([]byte, error) {
	var b bytes.Buffer
	err := jpeg.Encode(&b, image.NewGray(image.Rect(0, 0, 32, 20)), nil)
	return b.Bytes(), err
}

// PDF draws a different square on each page. Each stream is independently identifiable after extraction.
func PDF() []byte {
	var b bytes.Buffer
	b.WriteString("%PDF-1.4\n")
	var offsets []int
	object := func(body string) {
		offsets = append(offsets, b.Len())
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", len(offsets), body)
	}
	object("<< /Type /Catalog /Pages 2 0 R >>")
	object("<< /Type /Pages /Kids [3 0 R 5 0 R 7 0 R] /Count 3 /MediaBox [0 0 50 50] /Resources << >> >>")
	for i := 1; i <= 3; i++ {
		object(fmt.Sprintf("<< /Type /Page /Parent 2 0 R /Contents %d 0 R >>", 2*i+2))
		draw := fmt.Sprintf("0 0 %d %d re f\n", 10*i, 10*i)
		object(fmt.Sprintf("<< /Length %d >>\nstream\n%sendstream", len(draw), draw))
	}
	start := b.Len()
	b.WriteString("xref\n0 9\n0000000000 65535 f \n")
	for _, offset := range offsets {
		fmt.Fprintf(&b, "%010d 00000 n \n", offset)
	}
	fmt.Fprintf(&b, "trailer\n<< /Root 1 0 R /Size 9 >>\nstartxref\n%d\n%%%%EOF\n", start)
	return b.Bytes()
}
