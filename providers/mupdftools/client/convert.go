package client

import (
	"context"
	"strconv"

	"github.com/pascalandy/nicely/sdk/pdf"
	"github.com/pascalandy/nicely/sdk/provider"
)

// textDevices names the mutool format of each text format.
var textDevices = map[string]string{"text": "txt", "html": "html", "xhtml": "xhtml", "xml": "stext", "json": "stext.json"}

func textCheck(format string) func([]byte) error {
	switch format {
	case "html":
		return verifyEnds("<!DOCTYPE html>", "</html>")
	case "xhtml", "xml":
		return verifyXML
	case "json":
		return verifyJSON
	default:
		return verifyText
	}
}

// draw runs mutool draw without its accelerator file, which it would write beside the caller's cache.
func draw(s session, input, stage, format, pages string, options ...string) error {
	args := append([]string{"draw", "-a", "-q", "-F", format, "-o", stage}, options...)
	_, err := s.run(input, append(append(args, fileArg(input)), pageArgs(pages)...)...)
	return err
}

// readable draws the pages once in memory, at 10 dots per inch. mutool copies or skips a damaged image in a
// conversion without a word, and only a drawing reads its data. A sloppy PDF can print an error and still be whole.
func readable(s session, d Document, pages string) error {
	ended, err := s.run(d.Path, append([]string{"draw", "-a", "-s", "5", "-r", "10", fileArg(d.Path)}, pageArgs(pages)...)...)
	if err == nil && !d.PDF && inputErrors.Match(ended.Stderr) {
		return &Error{CodeInputInvalid, d.Path}
	}
	return err
}

func onePage(page int) string { return strconv.Itoa(page) }

// RenderPage renders one page as an image.
func (c Client) RenderPage(ctx context.Context, call provider.Call, input string, to Target, format string, page, resolution int) (Written, error) {
	check := verifyNetpbm
	if format == "png" {
		check = verifyPNG
	}
	return c.write(ctx, call, to, job{
		inputs: []string{input}, format: format, need: session.readDocument, plan: selected(onePage(page)), verify: check,
		make: func(s session, _ []Document, stage string, _ *Written) error {
			return draw(s, input, stage, format, onePage(page), "-r", strconv.Itoa(resolution))
		},
	})
}

// DrawSVG converts one page to an SVG drawing.
func (c Client) DrawSVG(ctx context.Context, call provider.Call, input string, to Target, page int) (Written, error) {
	return c.write(ctx, call, to, job{
		inputs: []string{input}, format: "svg", need: session.readDocument, plan: selected(onePage(page)), verify: verifyXML,
		make: func(s session, docs []Document, stage string, _ *Written) error {
			if err := readable(s, docs[0], onePage(page)); err != nil {
				return err
			}
			return draw(s, input, stage, "svg", onePage(page))
		},
	})
}

// ExtractText writes the text of a document, as plain text or with its structure.
func (c Client) ExtractText(ctx context.Context, call provider.Call, input string, to Target, format, pages string) (Written, error) {
	return c.write(ctx, call, to, job{
		inputs: []string{input}, format: format, need: session.readDocument, plan: selected(pages), verify: textCheck(format),
		make: func(s session, docs []Document, stage string, _ *Written) error {
			// These two formats hold a copy of each image.
			if format == "html" || format == "xhtml" {
				if err := readable(s, docs[0], pages); err != nil {
					return err
				}
			}
			return draw(s, input, stage, textDevices[format], pages)
		},
	})
}

// ReadScan recognizes the text of the page images, as plain text or as a searchable PDF.
func (c Client) ReadScan(ctx context.Context, call provider.Call, input string, to Target, format, language, pages string, resolution int) (Written, error) {
	return c.write(ctx, call, to, job{
		inputs: []string{input}, format: format, need: session.readDocument, plan: selected(pages),
		verify: map[string]func([]byte) error{"text": verifyText, "pdf": pdf.Verify}[format],
		make: func(s session, _ []Document, stage string, w *Written) error {
			device := map[string]string{"text": "ocr.txt", "pdf": "ocr.pdf"}[format]
			if err := draw(s, input, stage, device, pages, "-t", language, "-r", strconv.Itoa(resolution)); err != nil || format == "text" {
				return err
			}
			return s.reopen(stage, w)
		},
	})
}

// Convert writes a document as a PDF, a comic book archive, or a printer file.
func (c Client) Convert(ctx context.Context, call provider.Call, input string, to Target, format, pages string) (Written, error) {
	count := 0
	checks := map[string]func([]byte) error{
		"pdf": pdf.Verify, "cbz": verifyCBZ(&count), "ps": verifyEnds("%!PS", "%%EOF"),
		"pclm": pdf.Verify, "pcl": verifyEnds("\x1bE", "\x1b*rC"), "pwg": verifyPWG(&count),
	}
	return c.write(ctx, call, to, job{
		inputs: []string{input}, format: format, need: session.readDocument, plan: selected(pages), verify: checks[format],
		make: func(s session, docs []Document, stage string, w *Written) error {
			count = w.Pages
			if err := readable(s, docs[0], pages); err != nil {
				return err
			}
			args := []string{"convert", "-F", format, "-o", stage, fileArg(input)}
			if _, err := s.run(input, append(args, pageArgs(pages)...)...); err != nil || format != "pdf" {
				return err
			}
			return s.reopen(stage, w)
		},
	})
}

// Trace writes the drawing calls of the pages as XML.
func (c Client) Trace(ctx context.Context, call provider.Call, input string, to Target, pages string) (Written, error) {
	return c.write(ctx, call, to, job{
		inputs: []string{input}, format: "xml", need: session.readDocument, plan: selected(pages), verify: verifyXML,
		make: func(s session, _ []Document, stage string, _ *Written) error {
			return draw(s, input, stage, "trace", pages)
		},
	})
}

// Audit writes the HTML report of the space and the operators of a PDF.
func (c Client) Audit(ctx context.Context, call provider.Call, input string, to Target) (Written, error) {
	return c.write(ctx, call, to, job{
		inputs: []string{input}, format: "html", need: session.readPDF, plan: allPages, verify: verifyEnds("<html>", "</p>"),
		make: func(s session, _ []Document, stage string, _ *Written) error {
			_, err := s.run(input, "audit", "-o", stage, fileArg(input))
			return err
		},
	})
}
