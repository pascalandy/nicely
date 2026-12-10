package qpdf

import (
	"context"
	"strings"
	"time"

	"github.com/pascalandy/nicely/providers/qpdf/client"
)

type attachment struct {
	ID  string `json:"attachment_id"`
	Ref pdfRef `json:"ref"`
}

func listAttachments(r *request) execution {
	return func(ctx context.Context, c *client.Client) (report, error) {
		result, err := c.ListAttachments(ctx, r.probe())
		items := make([]attachment, 0, len(result.Attachments))
		lines := r.count("qpdf.text.attachments", len(result.Attachments))
		for _, item := range result.Attachments {
			items = append(items, attachment{item.Key, pdfRef(item.Ref)})
			lines = append(lines, r.text("qpdf.text.attachment", fields{
				"ID": display(item.Key), "Object": item.Ref.Object, "Generation": item.Ref.Generation,
			})...)
		}
		return report{fields{"attachments": items}, lines, result.Warnings}, err
	}
}

func exportAttachment(r *request) execution {
	id := r.flag("attachment-id")
	if id == "" {
		r.invalid("attachment-id", "required")
	}
	if path := r.flag("output"); path != "" {
		if r.output != "" {
			r.invalid("output", "one_output")
		}
		r.output = path
	}
	req := client.ExportAttachmentReq{Input: r.input, Output: r.output, Key: id, Common: r.common}
	return func(ctx context.Context, c *client.Client) (report, error) {
		result, err := c.ExportAttachment(ctx, req)
		return report{
			fields{"attachment_id": result.Attachment, "output": result.Output, "bytes": result.Bytes},
			r.text("qpdf.text.written", fields{"Path": display(result.Output)}), result.Warnings,
		}, err
	}
}

func addAttachment(r *request) execution {
	path := r.flag("file")
	r.needFile(path, "file")
	replace := r.is("replace-existing")
	if replace {
		r.change = "qpdf.confirm.attachment_replace"
	}
	creation, modification := r.date("creation-date"), r.date("mod-date")
	return writing(r, (*client.Client).AddAttachment, client.AddAttachmentReq{
		Input: r.input, Output: r.output, File: path, Common: r.common, Replace: replace,
		Key: r.flag("attachment-id"), Filename: r.flag("filename"), Description: r.flag("description"),
		MIMEType: r.flag("mimetype"), CreationDate: creation, ModDate: modification,
	})
}

func copyAttachments(r *request) execution {
	source := r.flag("source")
	r.needFile(source, "source")
	return writing(r, (*client.Client).CopyAttachments, client.CopyAttachmentsReq{
		Input: r.input, Output: r.output, Source: source, Prefix: r.flag("prefix"), Common: r.common,
	})
}

func removeAttachment(r *request) execution {
	id := r.flag("attachment-id")
	if id == "" {
		r.invalid("attachment-id", "required")
	}
	r.change = "qpdf.confirm.attachment_remove"
	return writing(r, (*client.Client).RemoveAttachment, client.RemoveAttachmentReq{
		Input: r.input, Output: r.output, Key: id, Common: r.common,
	})
}

func (r *request) date(name string) string {
	value := r.flag(name)
	if value == "" {
		return ""
	}
	date, prefix := strings.CutPrefix(value, "D:")
	if prefix && len(date) == 15 {
		if _, err := time.Parse("20060102150405Z", date); err == nil {
			return value
		}
	}
	if prefix && len(date) == 21 && date[17] == '\'' && date[20] == '\'' {
		offset := date[:17] + date[18:20]
		if _, err := time.Parse("20060102150405-0700", offset); err == nil {
			return value
		}
	}
	r.invalid(name, "date")
	return value
}
