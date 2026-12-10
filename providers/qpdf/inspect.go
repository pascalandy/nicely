package qpdf

import (
	"context"
	"encoding/base64"
	"strconv"
	"strings"

	"github.com/pascalandy/nicely/providers/qpdf/client"
)

func (r *request) probe() client.ProbeReq {
	return client.ProbeReq{Input: r.input, Common: r.common}
}

func checkPDF(r *request) execution {
	return func(ctx context.Context, c *client.Client) (report, error) {
		result, err := c.Check(ctx, r.probe())
		data := fields{"pdf_version": result.PDFVersion, "encrypted": result.Encrypted, "linearized": result.Linearized}
		lines := r.text("qpdf.text.checked", fields{"Version": result.PDFVersion})
		if result.MaxMemoryUsage > 0 {
			data["max_memory_usage"] = result.MaxMemoryUsage
			lines = append(lines, r.text("qpdf.text.memory_usage", fields{"Value": result.MaxMemoryUsage})...)
		}
		return report{data, lines, result.Warnings}, err
	}
}

func inspectEncrypted(r *request) execution {
	return func(ctx context.Context, c *client.Client) (report, error) {
		result, err := c.IsEncrypted(ctx, r.probe())
		return report{
			data:  fields{"encrypted": result.Encrypted},
			lines: r.text("qpdf.text.encrypted", fields{"Encrypted": result.Encrypted}),
		}, err
	}
}

func inspectPassword(r *request) execution {
	return func(ctx context.Context, c *client.Client) (report, error) {
		result, err := c.RequiresPassword(ctx, r.probe())
		return report{
			data: fields{
				"encrypted": result.Encrypted, "password_required": result.PasswordRequired, "password_valid": result.PasswordValid,
			},
			lines: r.text("qpdf.text.password", fields{"Required": result.PasswordRequired, "Valid": result.PasswordValid}),
		}, err
	}
}

func inspectEncryption(r *request) execution {
	req := client.ShowEncryptionReq{Input: r.input, Common: r.common, ShowKey: r.is("include-encryption-hex")}
	return func(ctx context.Context, c *client.Client) (report, error) {
		result, err := c.ShowEncryption(ctx, req)
		data := fields{"encrypted": result.Encrypted}
		lines := r.text("qpdf.text.encrypted", fields{"Encrypted": result.Encrypted})
		if result.Encrypted {
			data["revision"], data["permissions"] = result.Revision, result.Permissions
			data["password_match"], data["capabilities"] = result.PasswordMatch, result.Capabilities
			data["stream_method"], data["string_method"], data["file_method"] = result.StreamMethod, result.StringMethod, result.FileMethod
			lines = append(lines, r.text("qpdf.text.encryption", fields{"Revision": result.Revision, "Permissions": result.Permissions})...)
		}
		if req.ShowKey && result.EncryptionKey != "" {
			data["encryption_hex"] = result.EncryptionKey
			lines = append(lines, r.text("qpdf.text.encryption_hex", fields{"Hex": result.EncryptionKey})...)
		}
		return report{data, lines, result.Warnings}, err
	}
}

func inspectLinearization(r *request) execution {
	req := client.LinearizationReq{Input: r.input, Common: r.common, Show: r.is("details")}
	return func(ctx context.Context, c *client.Client) (report, error) {
		result, err := c.Linearization(ctx, req)
		data := fields{"linearized": result.Linearized, "valid": result.Valid}
		lines := r.text("qpdf.text.linearization", fields{"Linearized": result.Linearized, "Valid": result.Valid})
		if req.Show && result.Details != "" {
			data["details"] = result.Details
			lines = append(lines, result.Details)
		}
		return report{data, lines, result.Warnings}, err
	}
}

func inspectPageCount(r *request) execution {
	return func(ctx context.Context, c *client.Client) (report, error) {
		result, err := c.PageCount(ctx, r.probe())
		return report{fields{"pages": result.Pages}, r.count("qpdf.text.page_count", result.Pages), result.Warnings}, err
	}
}

type pdfRef struct {
	Object     int `json:"object"`
	Generation int `json:"generation"`
}

type pdfPage struct {
	Number   int         `json:"number"`
	Ref      pdfRef      `json:"ref"`
	Contents []pdfRef    `json:"contents"`
	Images   []pageImage `json:"images"`
}

type pageImage struct {
	Name   string `json:"name"`
	Ref    pdfRef `json:"ref"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
}

func inspectPages(r *request) execution {
	req := client.ShowPagesReq{Input: r.input, Common: r.common, WithImages: r.is("with-images")}
	return func(ctx context.Context, c *client.Client) (report, error) {
		result, err := c.ShowPages(ctx, req)
		pages := make([]pdfPage, 0, len(result.Pages))
		lines := r.count("qpdf.text.page_count", len(result.Pages))
		for _, page := range result.Pages {
			shown := pdfPage{Number: page.Number, Ref: pdfRef(page.Ref), Contents: []pdfRef{}, Images: []pageImage{}}
			for _, ref := range page.Contents {
				shown.Contents = append(shown.Contents, pdfRef(ref))
			}
			for _, image := range page.Images {
				shown.Images = append(shown.Images, pageImage{image.Name, pdfRef(image.Ref), image.Width, image.Height})
			}
			pages = append(pages, shown)
			lines = append(lines, r.text("qpdf.text.page", fields{
				"Number": page.Number, "Object": page.Ref.Object, "Generation": page.Ref.Generation, "Images": len(page.Images),
			})...)
		}
		return report{fields{"pages": pages}, lines, result.Warnings}, err
	}
}

func inspectObject(r *request) execution {
	object := r.flag("object")
	if !validObject(object) {
		r.invalid("object", "object")
	}
	stream := r.flag("stream-data")
	if stream != "" && stream != "raw" && stream != "filtered" {
		r.invalid("stream-data", "object_stream")
	}
	req := client.ShowObjectReq{
		Input: r.input, Common: r.common, Object: object,
		RawStreamData: stream == "raw", FilteredStreamData: stream == "filtered",
	}
	return func(ctx context.Context, c *client.Client) (report, error) {
		result, err := c.ShowObject(ctx, req)
		data := base64.StdEncoding.EncodeToString(result.Data)
		lines := r.text("qpdf.text.object", fields{"Object": result.Object, "Bytes": len(result.Data)})
		if !r.call.JSON && err == nil {
			if stream == "" {
				lines = append(lines, strings.TrimRight(string(result.Data), "\r\n"))
			} else {
				lines = append(lines, data)
			}
		}
		return report{fields{"object": result.Object, "data_base64": data}, lines, result.Warnings}, err
	}
}

type xrefEntry struct {
	Ref        pdfRef `json:"ref"`
	Compressed bool   `json:"compressed"`
	Offset     int64  `json:"offset"`
	Stream     int    `json:"stream"`
	Index      int    `json:"index"`
}

func inspectXref(r *request) execution {
	return func(ctx context.Context, c *client.Client) (report, error) {
		result, err := c.ShowXref(ctx, r.probe())
		entries := make([]xrefEntry, 0, len(result.Entries))
		for _, entry := range result.Entries {
			entries = append(entries, xrefEntry{pdfRef(entry.Ref), entry.Compressed, entry.Offset, entry.Stream, entry.Index})
		}
		return report{fields{"entries": entries}, r.count("qpdf.text.xref", len(entries)), result.Warnings}, err
	}
}

func validObject(value string) bool {
	if value == "trailer" {
		return true
	}
	object, generation, provided := strings.Cut(value, ",")
	return positive(object) && (!provided || digits(generation))
}

func positive(value string) bool {
	n, err := strconv.ParseUint(value, 10, 64)
	return err == nil && n > 0
}

func digits(value string) bool {
	_, err := strconv.ParseUint(value, 10, 64)
	return err == nil
}
