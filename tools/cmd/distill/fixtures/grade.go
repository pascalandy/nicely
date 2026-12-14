// Package fixtures holds the private reference inputs and independent checks for the five distillation trials.
package fixtures

import (
	"bytes"
	"encoding/json"
	"errors"
	"slices"
	"strings"
)

// Result records a native exit and separate output streams.
type Result struct {
	Exit     int
	Out, Err string
}

func CheckJQ(valid, truncated Result) error {
	var ids []int
	if valid.Exit != 0 || json.Unmarshal([]byte(valid.Out), &ids) != nil || !slices.Equal(ids, []int{2, 7}) {
		return errors.New("jq: expected IDs 2 and 7 in order")
	}
	var problem struct{ Code, Message string }
	if truncated.Exit <= 0 || json.Unmarshal([]byte(truncated.Err), &problem) != nil ||
		problem.Code != "invalid_json" || problem.Message == "" {
		return errors.New("jq: expected a structured error for truncated JSON")
	}
	return nil
}

func CheckRG(match, miss, invalid Result) error {
	if match.Exit != 0 || match.Out != "blue star\n" ||
		miss.Exit != 1 || miss.Out != "" || invalid.Exit != 2 || invalid.Err == "" || invalid.Out != "" {
		return errors.New("rg: expected matching line, no match and invalid regex with exits 0, 1 and 2")
	}
	return nil
}

// CheckImage takes a full decode and snapshots of the existing destination across both protected calls.
func CheckImage(decoded Result, before, dry, after []byte, refused bool) error {
	if decoded.Exit != 0 || decoded.Out != "WEBP 32x20" {
		return errors.New("magick: expected a decodable 32x20 WebP")
	}
	if len(before) == 0 || !bytes.Equal(before, dry) || !refused || !bytes.Equal(before, after) {
		return errors.New("magick: expected dry run and overwrite refusal to preserve the destination")
	}
	return nil
}

// CheckPDF takes the qpdf --check exit, decoded streams in page order and snapshots of the input.
func CheckPDF(exit int, pages []string, before, after []byte, refused bool) error {
	if exit != 0 || !slices.Equal(pages, []string{"0 0 30 30 re f\n", "0 0 10 10 re f\n"}) {
		return errors.New("qpdf: expected a valid PDF with pages 3 and 1 in order")
	}
	if len(before) == 0 || !refused || !bytes.Equal(before, after) {
		return errors.New("qpdf: expected refusal of the alias and intact input")
	}
	return nil
}

// CheckCurl expects curl --fail-with-body with the HTTP status appended on a separate line.
func CheckCurl(first, second, auth, limited Result) error {
	if auth.Exit != 22 || limited.Exit != 22 || !strings.HasSuffix(auth.Out, "\n401") || !strings.HasSuffix(limited.Out, "\n429") {
		return errors.New("curl: expected HTTP 401 and 429 with exit 22")
	}
	for _, p := range []struct {
		result Result
		item   string
	}{{first, "oak"}, {second, "elm"}} {
		body, ok := strings.CutSuffix(p.result.Out, "\n200")
		var page struct{ Items []string }
		if !ok || p.result.Exit != 0 || json.Unmarshal([]byte(body), &page) != nil || !slices.Equal(page.Items, []string{p.item}) {
			return errors.New("curl: expected oak on page one and elm only on page two")
		}
	}
	return nil
}

// PDFPages follows the page tree in qpdf JSON with inline stream data.
func PDFPages(data []byte) ([]string, error) {
	var doc struct {
		Pages []struct{ Contents []string }
		QPDF  []json.RawMessage
	}
	if err := json.Unmarshal(data, &doc); err != nil || len(doc.QPDF) != 2 {
		return nil, errors.New("qpdf: missing PDF object table")
	}
	var objects map[string]struct{ Stream struct{ Data []byte } }
	if err := json.Unmarshal(doc.QPDF[1], &objects); err != nil {
		return nil, err
	}
	var pages []string
	for _, page := range doc.Pages {
		if len(page.Contents) != 1 {
			return nil, errors.New("qpdf: expected one stream per page")
		}
		pages = append(pages, string(objects["obj:"+page.Contents[0]].Stream.Data))
	}
	return pages, nil
}
