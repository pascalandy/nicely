package qpdf

import (
	"context"
	"encoding/json"

	"github.com/pascalandy/nicely/providers/qpdf/client"
)

func exportJSON(r *request) execution {
	version, sections, objects, stream := r.jsonOptions(false)
	req := client.JSONExportReq{
		Input: r.input, Version: version, Keys: sections, Objects: objects, StreamData: stream, Common: r.common,
		DecodeLevel: r.optional("decode-level", client.ValidateDecodeLevel), TestJSONSchema: r.is("test-json-schema"),
	}
	return func(ctx context.Context, c *client.Client) (report, error) {
		result, err := c.JSONExport(ctx, req)
		var lines []string
		if !r.call.JSON && err == nil {
			raw, marshalErr := json.MarshalIndent(result.Data, "", "  ")
			if marshalErr != nil {
				return report{}, marshalErr
			}
			lines = []string{string(raw)}
		}
		return report{fields{"json_version": result.Version, "document": result.Data}, lines, result.Warnings}, err
	}
}

func writeJSON(r *request) execution {
	version, sections, objects, stream := r.jsonOptions(true)
	prefix := r.flag("stream-prefix")
	if prefix != "" && stream != "file" {
		r.invalid("stream-prefix", "stream_prefix")
	}
	if stream == "file" {
		r.streams = r.pick("stream-prefix", r.output)
	}
	req := client.JSONWriteReq{
		Input: r.input, Output: r.output, Version: version, Keys: sections,
		Objects: objects, StreamData: stream, StreamPrefix: prefix, Common: r.common,
		DecodeLevel: r.optional("decode-level", client.ValidateDecodeLevel),
	}
	return func(ctx context.Context, c *client.Client) (report, error) {
		req.NoOverwrite = !r.conflict && !r.is("force")
		result, err := c.JSONWrite(ctx, req)
		return r.writeReport(result), err
	}
}

func createJSON(r *request) execution {
	return writing(r, (*client.Client).JSONCreate, client.JSONCreateReq{
		Input: r.input, Output: r.output, Common: r.common,
	})
}

func updateJSON(r *request) execution {
	path := r.flag("json-file")
	r.needFile(path, "json-file")
	return writing(r, (*client.Client).JSONUpdate, client.JSONUpdateReq{
		Input: r.input, JSON: path, Output: r.output, Common: r.common,
	})
}

func (r *request) jsonOptions(write bool) (int, []string, []string, string) {
	version := r.number("json-version", 2)
	if version != 2 && (write || version != 1) {
		r.invalid("json-version", "json_version")
	}
	sections, objects := r.list("section"), r.list("object")
	for _, section := range sections {
		switch section {
		case "acroform", "attachments", "encrypt", "outlines", "pagelabels", "pages":
		case "objectinfo", "objects":
			if write {
				r.invalid("section", "sections")
			} else if version != 1 {
				r.invalid("section", "sections_v1")
			}
		case "qpdf":
			if version != 2 {
				r.invalid("section", "sections_v2")
			}
		default:
			r.invalid("section", "sections")
		}
	}
	for _, object := range objects {
		if !validObject(object) {
			r.invalid("object", "object")
		}
	}
	stream := r.optional("stream-data", func(value string) error {
		return client.ValidateJSONStreamData(value, write)
	})
	return version, sections, objects, stream
}
