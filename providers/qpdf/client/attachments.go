package client

import (
	"context"
	"fmt"
	"strconv"
	"strings"
)

type Attachment struct {
	Key string
	Ref PDFRef
}

type AttachmentListResult struct {
	Attachments []Attachment
	Warnings    []string
}

type ExportAttachmentReq struct {
	Input  string
	Key    string
	Output string
	Common CommonOpts
}

type ExportAttachmentResult struct {
	Attachment string
	Output     string
	Bytes      int
	Warnings   []string
}

type AddAttachmentReq struct {
	Input        string
	Output       string
	File         string
	CreationDate string
	Description  string
	Filename     string
	Key          string
	MIMEType     string
	ModDate      string
	Replace      bool
	Common       CommonOpts
}

type CopyAttachmentsReq struct {
	Input  string
	Output string
	Source string
	Prefix string
	Common CommonOpts
}

type RemoveAttachmentReq struct {
	Input  string
	Output string
	Key    string
	Common CommonOpts
}

func (c *Client) ListAttachments(ctx context.Context, req ProbeReq) (AttachmentListResult, error) {
	// Verbose qpdf interleaves attachment entries with unstructured detail blocks.
	req.Common.Verbose = false
	raw, warnings, err := c.inspect(ctx, req, modeNormal, largeOutput, "--list-attachments")
	if err != nil {
		return AttachmentListResult{}, err
	}
	attachments := []Attachment{}
	text := string(raw.stdout)
	if text != "" && text != fileArg(req.Input)+" has no embedded files\n" {
		var keyStart strings.Builder
		for text != "" {
			line, rest, _ := strings.Cut(text, "\n")
			text = rest
			split := strings.LastIndex(line, " -> ")
			if split >= 0 {
				object, generation, _ := strings.Cut(line[split+4:], ",")
				if ref, ok := parseRef(object, generation); ok {
					attachments = append(attachments, Attachment{Key: keyStart.String() + line[:split], Ref: ref})
					keyStart.Reset()
					continue
				}
			}
			keyStart.WriteString(line)
			keyStart.WriteByte('\n')
		}
		if len(attachments) == 0 || keyStart.Len() != 0 {
			return AttachmentListResult{}, malformed("attachment list")
		}
	}
	return AttachmentListResult{Attachments: attachments, Warnings: warnings}, nil
}

func (c *Client) ExportAttachment(ctx context.Context, req ExportAttachmentReq) (ExportAttachmentResult, error) {
	if req.Key == "" {
		return ExportAttachmentResult{}, missing("key")
	}
	if req.Output == "" {
		return ExportAttachmentResult{}, missing("output")
	}
	raw, warnings, err := c.inspect(ctx, ProbeReq{Input: req.Input, Common: req.Common}, modeNormal, largeOutput, "--show-attachment="+req.Key)
	if err != nil {
		return ExportAttachmentResult{}, err
	}
	if err := writeAtomicBytes(req.Output, raw.stdout); err != nil {
		return ExportAttachmentResult{}, &RuntimeError{Reason: fmt.Sprintf("write attachment to %s: %v", strconv.Quote(req.Output), err)}
	}
	return ExportAttachmentResult{Attachment: req.Key, Output: req.Output, Bytes: len(raw.stdout), Warnings: warnings}, nil
}

func (c *Client) AddAttachment(ctx context.Context, req AddAttachmentReq) (WriteResult, error) {
	if req.File == "" {
		return WriteResult{}, missing("file")
	}
	args := []string{"--add-attachment", fileArg(req.File)}
	args = valueArg(args, "creationdate", req.CreationDate)
	args = valueArg(args, "description", req.Description)
	args = valueArg(args, "filename", req.Filename)
	args = valueArg(args, "key", req.Key)
	args = valueArg(args, "mimetype", req.MIMEType)
	args = valueArg(args, "moddate", req.ModDate)
	args = flag(args, "replace", req.Replace)
	return c.write(ctx, SimpleWriteReq{Input: req.Input, Output: req.Output, Common: req.Common}, append(args, "--")...)
}

func (c *Client) CopyAttachments(ctx context.Context, req CopyAttachmentsReq) (WriteResult, error) {
	if req.Source == "" {
		return WriteResult{}, missing("source")
	}
	args := valueArg([]string{"--copy-attachments-from", fileArg(req.Source)}, "prefix", req.Prefix)
	return c.write(ctx, SimpleWriteReq{Input: req.Input, Output: req.Output, Common: req.Common}, append(args, "--")...)
}

func (c *Client) RemoveAttachment(ctx context.Context, req RemoveAttachmentReq) (WriteResult, error) {
	if req.Key == "" {
		return WriteResult{}, missing("key")
	}
	return c.write(ctx, SimpleWriteReq{Input: req.Input, Output: req.Output, Common: req.Common}, "--remove-attachment="+req.Key)
}
