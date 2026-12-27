package client

import (
	"context"
	"strings"
)

type AttachmentEntry struct {
	Key           string                      `json:"attachment_id"`
	Ref           PDFRef                      `json:"ref"`
	Description   string                      `json:"description,omitempty"`
	PreferredName string                      `json:"preferred_name,omitempty"`
	Names         map[string]string           `json:"names,omitempty"`
	Streams       map[string]AttachmentStream `json:"streams,omitempty"`
}

type AttachmentStream struct {
	Ref          PDFRef `json:"ref"`
	CreationDate string `json:"creation_date,omitempty"`
	ModDate      string `json:"mod_date,omitempty"`
	MimeType     string `json:"mime_type,omitempty"`
	Checksum     string `json:"checksum,omitempty"`
}

type AttachmentListResult struct {
	Attachments []AttachmentEntry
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
	Input              string
	Output             string
	Source             string
	SourcePasswordFile string
	Prefix             string
	Common             CommonOpts
}

type RemoveAttachmentReq struct {
	Input  string
	Output string
	Key    string
	Common CommonOpts
}

func (c *Client) ListAttachments(ctx context.Context, req ProbeReq) (AttachmentListResult, error) {
	raw, warnings, err := c.inspect(ctx, req, modeNormal, largeOutput, "--list-attachments")
	if err != nil {
		return AttachmentListResult{}, err
	}
	text := string(raw.stdout)
	attachments := []AttachmentEntry{}
	if text == "" || text == fileArg(req.Input)+" has no embedded files\n" {
		return AttachmentListResult{Attachments: attachments, Warnings: warnings}, nil
	}
	for text != "" {
		entry, rest, ok := nextAttachment(text)
		if !ok {
			return AttachmentListResult{}, malformed("attachment list")
		}
		if req.Common.Verbose {
			rest, ok = entry.readVerbose(rest)
			if !ok {
				return AttachmentListResult{}, malformed("verbose attachment list")
			}
		}
		attachments = append(attachments, entry)
		text = rest
	}
	return AttachmentListResult{Attachments: attachments, Warnings: warnings}, nil
}

func nextAttachment(text string) (AttachmentEntry, string, bool) {
	var key strings.Builder
	for text != "" {
		line, rest, _ := strings.Cut(text, "\n")
		text = rest
		split := strings.LastIndex(line, " -> ")
		if split >= 0 {
			if ref, ok := attachmentRef(line[split+4:]); ok {
				return AttachmentEntry{Key: key.String() + line[:split], Ref: ref}, rest, true
			}
		}
		key.WriteString(line)
		key.WriteByte('\n')
	}
	return AttachmentEntry{}, "", false
}

func attachmentRef(text string) (PDFRef, bool) {
	object, generation, _ := strings.Cut(text, ",")
	return parseRef(object, generation)
}

func (a *AttachmentEntry) readVerbose(text string) (string, bool) {
	var found bool
	if description, ok := strings.CutPrefix(text, "  description: "); ok {
		a.Description, text, found = strings.Cut(description, "\n  preferred name: ")
	} else {
		text, found = strings.CutPrefix(text, "  preferred name: ")
	}
	if !found {
		return "", false
	}
	a.PreferredName, text, found = strings.Cut(text, "\n  all names:\n")
	if !found {
		return "", false
	}
	names, text, found := strings.Cut(text, "\n  all data streams:\n")
	if !found {
		return "", false
	}
	a.Names, found = readAttachmentNames(names)
	if !found {
		return "", false
	}
	a.Streams = make(map[string]AttachmentStream)
	preferredStream := false
	for {
		name, value, rest, ok := attachmentMapping(text)
		if !ok {
			return text, preferredStream
		}
		if _, duplicate := a.Streams[name]; duplicate {
			return "", false
		}
		ref, ok := attachmentRef(value)
		if !ok {
			return "", false
		}
		preferredStream = preferredStream || ref == a.Ref
		stream := AttachmentStream{Ref: ref}
		text, ok = stream.readDetails(rest)
		if !ok {
			return "", false
		}
		a.Streams[name] = stream
	}
}

func readAttachmentNames(text string) (map[string]string, bool) {
	names := make(map[string]string)
	var current string
	for line := range strings.SplitSeq(text, "\n") {
		name, value, _, mapping := attachmentMapping(line)
		if mapping {
			if _, duplicate := names[name]; duplicate {
				return nil, false
			}
			names[name] = value
			current = name
			continue
		}
		if current == "" {
			return nil, false
		}
		names[current] += "\n" + line
	}
	return names, true
}

func readAttachmentField(text, prefix string, dest *string) (string, bool) {
	line, rest, _ := strings.Cut(text, "\n")
	if value, ok := strings.CutPrefix(line, prefix); ok {
		*dest = value
		return rest, true
	}
	return text, false
}

func attachmentMapping(text string) (name, value, rest string, ok bool) {
	line, rest, _ := strings.Cut(text, "\n")
	body, indented := strings.CutPrefix(line, "    /")
	name, value, arrow := strings.Cut(body, " -> ")
	return "/" + name, value, rest, indented && arrow && name != ""
}

func (s *AttachmentStream) readDetails(text string) (string, bool) {
	for _, detail := range []struct {
		label string
		value *string
	}{
		{"creation date", &s.CreationDate},
		{"modification date", &s.ModDate},
		{"mime type", &s.MimeType},
		{"checksum", &s.Checksum},
	} {
		var found bool
		text, found = readAttachmentField(text, "      "+detail.label+": ", detail.value)
		if !found {
			return "", false
		}
	}
	return text, true
}

func (c *Client) ExportAttachment(ctx context.Context, req ExportAttachmentReq) (ExportAttachmentResult, error) {
	if req.Key == "" {
		return ExportAttachmentResult{}, missing("key")
	}
	if req.Output == "" {
		return ExportAttachmentResult{}, missing("output")
	}
	if err := validateWritePaths(req.Input, req.Output); err != nil {
		return ExportAttachmentResult{}, err
	}
	staged, err := stageOutput(req.Output)
	if err != nil {
		return ExportAttachmentResult{}, err
	}
	defer staged.cleanup()
	raw, warnings, err := c.inspect(ctx, ProbeReq{Input: req.Input, Common: req.Common}, modeNormal, largeOutput, "--show-attachment="+req.Key)
	if err != nil {
		return ExportAttachmentResult{}, err
	}
	if err := staged.writeAtomicBytes(ctx, raw.stdout); err != nil {
		return ExportAttachmentResult{}, err
	}
	return ExportAttachmentResult{Attachment: req.Key, Output: req.Output, Bytes: len(raw.stdout), Warnings: warnings}, nil
}

func (c *Client) AddAttachment(ctx context.Context, req AddAttachmentReq) (WriteResult, error) {
	if req.File == "" {
		return WriteResult{}, missing("file")
	}
	if req.MIMEType != "" {
		if err := ValidateMIMEType(req.MIMEType); err != nil {
			return WriteResult{}, err
		}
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
	args, err := passwordArg([]string{"--copy-attachments-from", fileArg(req.Source)}, "password", req.SourcePasswordFile)
	if err != nil {
		return WriteResult{}, err
	}
	args = valueArg(args, "prefix", req.Prefix)
	return c.write(ctx, SimpleWriteReq{Input: req.Input, Output: req.Output, Common: req.Common}, append(args, "--")...)
}

func (c *Client) RemoveAttachment(ctx context.Context, req RemoveAttachmentReq) (WriteResult, error) {
	if req.Key == "" {
		return WriteResult{}, missing("key")
	}
	return c.write(ctx, SimpleWriteReq{Input: req.Input, Output: req.Output, Common: req.Common}, "--remove-attachment="+req.Key)
}
