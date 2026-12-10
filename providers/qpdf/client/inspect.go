package client

import (
	"context"
	"strconv"
	"strings"
)

type ProbeReq struct {
	Input  string
	Common CommonOpts
}

type CheckReq = ProbeReq

type CheckResult struct {
	PDFVersion     string
	Encrypted      bool
	Linearized     bool
	Messages       []string
	MaxMemoryUsage int64
	Warnings       []string
}

type EncryptedResult struct {
	Encrypted bool
}

type PasswordProbeResult struct {
	Encrypted        bool
	PasswordRequired bool
	PasswordValid    bool
}

type ShowEncryptionReq struct {
	Input   string
	Common  CommonOpts
	ShowKey bool
}

type EncryptionResult struct {
	Encrypted     bool
	Revision      int
	Permissions   int
	PasswordMatch string
	EncryptionKey string
	StreamMethod  string
	StringMethod  string
	FileMethod    string
	Capabilities  map[string]bool
	Warnings      []string
}

type LinearizationReq struct {
	Input  string
	Common CommonOpts
	Show   bool
}

type LinearizationResult struct {
	Linearized bool
	Valid      bool
	Details    string
	Warnings   []string
}

type PageCountResult struct {
	Pages    int
	Warnings []string
}

type ShowPagesReq struct {
	Input      string
	Common     CommonOpts
	WithImages bool
}

type PagesResult struct {
	Pages    []Page
	Warnings []string
}

type ShowObjectReq struct {
	Input              string
	Common             CommonOpts
	Object             string
	RawStreamData      bool
	FilteredStreamData bool
}

type ObjectResult struct {
	Object   string
	Data     []byte
	Warnings []string
}

type XrefResult struct {
	Entries  []XrefEntry
	Warnings []string
}

func (c *Client) inspect(ctx context.Context, req ProbeReq, mode exitMode, output outputMode, flags ...string) (rawResult, []string, error) {
	if req.Input == "" {
		return rawResult{}, nil, missing("input")
	}
	return c.invoke(ctx, req.Common, req.Input, exitRules{mode: mode}, output, append([]string{fileArg(req.Input)}, flags...)...)
}

func (c *Client) Check(ctx context.Context, req CheckReq) (CheckResult, error) {
	raw, warnings, err := c.inspect(ctx, req, modeCheck, smallOutput, "--check")
	if err != nil {
		return CheckResult{}, err
	}
	result := CheckResult{Warnings: warnings}
	if req.Common.ReportMemoryUsage {
		result.MaxMemoryUsage, err = parseMemoryUsage(string(raw.stderr))
		if err != nil {
			return CheckResult{}, err
		}
	}
	var encryptionSeen, linearizationSeen bool
	for _, line := range textLines(string(raw.stdout)) {
		switch line {
		case "File is not encrypted":
			result.Encrypted, encryptionSeen = false, true
		case "File is encrypted":
			result.Encrypted, encryptionSeen = true, true
		case "File is not linearized":
			result.Linearized, linearizationSeen = false, true
		case "File is linearized":
			result.Linearized, linearizationSeen = true, true
		case "No syntax or stream encoding errors found; the file may still contain",
			"errors that qpdf cannot detect":
			result.Messages = append(result.Messages, line)
		default:
			name, value, _ := strings.Cut(line, ": ")
			if name == "PDF Version" {
				result.PDFVersion = value
			}
			if value, ok := strings.CutPrefix(line, "R = "); ok {
				if revision, err := strconv.Atoi(value); err == nil && revision > 0 {
					result.Encrypted, encryptionSeen = true, true
				}
			}
		}
	}
	if result.PDFVersion == "" || !encryptionSeen || !linearizationSeen {
		return CheckResult{}, malformed("check output")
	}
	return result, nil
}

func (c *Client) IsEncrypted(ctx context.Context, req ProbeReq) (EncryptedResult, error) {
	raw, _, err := c.inspect(ctx, req, modeIsEncrypted, discardOutput, "--is-encrypted")
	if err != nil {
		return EncryptedResult{}, err
	}
	return EncryptedResult{Encrypted: raw.exit == 0}, nil
}

func (c *Client) RequiresPassword(ctx context.Context, req ProbeReq) (PasswordProbeResult, error) {
	raw, _, err := c.inspect(ctx, req, modeRequiresPassword, discardOutput, "--requires-password")
	if err != nil {
		return PasswordProbeResult{}, err
	}
	return PasswordProbeResult{Encrypted: raw.exit != 2, PasswordRequired: raw.exit == 0, PasswordValid: raw.exit == 3}, nil
}

func (c *Client) ShowEncryption(ctx context.Context, req ShowEncryptionReq) (EncryptionResult, error) {
	flags := flag([]string{"--show-encryption"}, "show-encryption-key", req.ShowKey)
	raw, warnings, err := c.inspect(ctx, ProbeReq{Input: req.Input, Common: req.Common}, modeNormal, smallOutput, flags...)
	if err != nil {
		return EncryptionResult{}, err
	}
	lines := textLines(string(raw.stdout))
	if len(lines) > 0 && lines[0] == "Incorrect password supplied" {
		return EncryptionResult{}, &InvalidPasswordError{Reason: lines[0]}
	}
	result := EncryptionResult{Warnings: warnings}
	if len(lines) == 1 && lines[0] == "File is not encrypted" {
		return result, nil
	}
	if len(lines) < 2 {
		return EncryptionResult{}, malformed("encryption output")
	}
	revision, revisionOK := cutInt(lines[0], "R = ")
	permissions, permissionsOK := cutInt(lines[1], "P = ")
	if !revisionOK || revision <= 0 || !permissionsOK {
		return EncryptionResult{}, malformed("encryption output")
	}
	result.Encrypted, result.Revision, result.Permissions = true, revision, permissions
	result.Capabilities = make(map[string]bool)
	for _, line := range lines[2:] {
		switch line {
		case "Supplied password is user password":
			result.PasswordMatch = "user"
		case "Supplied password is owner password":
			result.PasswordMatch = "owner"
		default:
			if err := result.readLine(line, req.ShowKey); err != nil {
				return EncryptionResult{}, err
			}
		}
	}
	if req.ShowKey && result.EncryptionKey == "" {
		return EncryptionResult{}, malformed("encryption key")
	}
	return result, nil
}

func (c *Client) Linearization(ctx context.Context, req LinearizationReq) (LinearizationResult, error) {
	flags := flag([]string{"--check-linearization"}, "show-linearization", req.Show)
	common := req.Common
	// An empty warning response from qpdf can mean the linearization is invalid.
	common.WarningExit0 = false
	raw, warnings, err := c.inspect(ctx, ProbeReq{Input: req.Input, Common: common}, modeNormal, largeOutput, flags...)
	if err != nil {
		return LinearizationResult{}, err
	}
	if req.Common.WarningExit0 {
		warnings = nil
	}
	return parseLinearization(fileArg(req.Input), req.Show, raw, warnings)
}

func (c *Client) PageCount(ctx context.Context, req ProbeReq) (PageCountResult, error) {
	raw, warnings, err := c.inspect(ctx, req, modeNormal, smallOutput, "--show-npages")
	if err != nil {
		return PageCountResult{}, err
	}
	pages, err := strconv.Atoi(strings.TrimSpace(string(raw.stdout)))
	if err != nil || pages < 0 {
		return PageCountResult{}, malformed("page count")
	}
	return PageCountResult{Pages: pages, Warnings: warnings}, nil
}

func (c *Client) ShowPages(ctx context.Context, req ShowPagesReq) (PagesResult, error) {
	flags := flag([]string{"--show-pages"}, "with-images", req.WithImages)
	raw, warnings, err := c.inspect(ctx, ProbeReq{Input: req.Input, Common: req.Common}, modeNormal, largeOutput, flags...)
	if err != nil {
		return PagesResult{}, err
	}
	pages, err := parsePages(string(raw.stdout))
	if err != nil {
		return PagesResult{}, err
	}
	return PagesResult{Pages: pages, Warnings: warnings}, nil
}

func (c *Client) ShowObject(ctx context.Context, req ShowObjectReq) (ObjectResult, error) {
	if req.Object == "" {
		return ObjectResult{}, missing("object")
	}
	if req.RawStreamData && req.FilteredStreamData {
		return ObjectResult{}, &UsageError{Name: "raw-stream-data", Reason: "raw and filtered stream data are mutually exclusive"}
	}
	flags := flag([]string{"--show-object=" + req.Object}, "raw-stream-data", req.RawStreamData)
	flags = flag(flags, "filtered-stream-data", req.FilteredStreamData)
	raw, warnings, err := c.inspect(ctx, ProbeReq{Input: req.Input, Common: req.Common}, modeNormal, largeOutput, flags...)
	if err != nil {
		return ObjectResult{}, err
	}
	if !req.RawStreamData && !req.FilteredStreamData && len(textLines(string(raw.stdout))) == 0 {
		return ObjectResult{}, malformed("object output")
	}
	return ObjectResult{Object: req.Object, Data: raw.stdout, Warnings: warnings}, nil
}

func (c *Client) ShowXref(ctx context.Context, req ProbeReq) (XrefResult, error) {
	raw, warnings, err := c.inspect(ctx, req, modeNormal, largeOutput, "--show-xref")
	if err != nil {
		return XrefResult{}, err
	}
	entries, err := parseXref(string(raw.stdout))
	if err != nil {
		return XrefResult{}, err
	}
	return XrefResult{Entries: entries, Warnings: warnings}, nil
}

func cutInt(line, prefix string) (int, bool) {
	value, ok := strings.CutPrefix(line, prefix)
	n, err := strconv.Atoi(value)
	return n, ok && err == nil
}
