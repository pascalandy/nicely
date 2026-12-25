package client

import (
	"context"
	"regexp"
	"strconv"
	"strings"

	"github.com/pascalandy/nicely/sdk/provider"
)

// Signature is the state of one signature field. Intact means that the signed bytes match their digest.
// Unchanged means that nobody saved an edit after it. Trusted needs a certificate that MuPDF accepts.
type Signature struct {
	Object    int    `json:"object"`
	Signed    bool   `json:"signed"`
	Intact    bool   `json:"intact"`
	Unchanged bool   `json:"unchanged"`
	Trusted   bool   `json:"trusted"`
	Signer    string `json:"signer"`
	Detail    string `json:"detail"`
}

func anySigned(list []Signature) bool {
	for _, one := range list {
		if one.Signed {
			return true
		}
	}
	return false
}

func anyUnsigned(list []Signature) bool {
	for _, one := range list {
		if !one.Signed {
			return true
		}
	}
	return false
}

var signatureHead = regexp.MustCompile(`^Verifying signature (\d+):$`)

func (s session) signatures(input string) ([]Signature, error) {
	ended, err := s.run(input, "sign", "-v", fileArg(input))
	if err != nil {
		return nil, err
	}
	return parseSignatures(string(ended.Stdout))
}

// parseSignatures reads the lines of mutool sign -v. It calls a signature intact only on the exact line that says so.
func parseSignatures(text string) ([]Signature, error) {
	var list []Signature
	valid, digest, certificate := false, false, false
	finish := func() {
		if len(list) == 0 {
			return
		}
		last := &list[len(list)-1]
		last.Intact = last.Signed && valid && !digest
		last.Unchanged = last.Unchanged && last.Intact
		last.Trusted = last.Intact && last.Signer != "" && !certificate
	}
	for line := range strings.SplitSeq(strings.TrimRight(text, "\n"), "\n") {
		if head := signatureHead.FindStringSubmatch(line); head != nil {
			finish()
			object, _ := strconv.Atoi(head[1])
			list = append(list, Signature{Object: object, Signed: true})
			valid, digest, certificate = false, false, false
			continue
		}
		detail, indented := strings.CutPrefix(line, "\t")
		if len(list) == 0 || !indented {
			return nil, drifted("sign")
		}
		last := &list[len(list)-1]
		switch {
		case detail == "Signature is not signed.":
			last.Signed = false
		case strings.HasPrefix(detail, "Distinguished name: "):
			last.Signer = strings.TrimPrefix(detail, "Distinguished name: ")
			continue
		case strings.HasPrefix(detail, "Digest error:"):
			digest = true
		case strings.HasPrefix(detail, "Certificate error:"):
			certificate = true
		case detail == "The document is unchanged since signing.":
			valid, last.Unchanged = true, true
		case detail == "The signature is valid but there have been edits since signing.":
			valid = true
		}
		last.Detail = strings.TrimSpace(last.Detail + " " + detail)
	}
	finish()
	return list, nil
}

// CheckSignatures verifies each signature field of a PDF.
func (c Client) CheckSignatures(ctx context.Context, call provider.Call, input string) ([]Signature, error) {
	s, _, err := c.reading(ctx, call, input, true)
	if err != nil {
		return nil, err
	}
	return s.signatures(input)
}

// ClearSignatures removes the signatures and keeps their fields. The result is an incremental update.
func (c Client) ClearSignatures(ctx context.Context, call provider.Call, input string, to Target) (Written, error) {
	plan := func(s session, docs []Document) (int, error) {
		found, err := s.signatures(input)
		if err == nil && !anySigned(found) {
			err = &Error{CodeSignatureMissing, input}
		}
		return docs[0].Pages, err
	}
	return c.rewrite(ctx, call, []string{input}, to, plan, func(stage string) []string {
		return []string{"sign", "-c", "-o", stage, fileArg(input)}
	}, true)
}

// Sign signs each empty signature field with a PKCS 12 certificate, as an incremental update.
func (c Client) Sign(ctx context.Context, call provider.Call, input string, to Target, certificate, passwordFile string) (Written, error) {
	return c.write(ctx, call, to, job{
		inputs: []string{input}, support: []string{certificate, passwordFile}, format: "pdf", need: session.readPDF, verify: loosePDF,
		plan: func(s session, docs []Document) (int, error) {
			found, err := s.signatures(input)
			if err == nil && !anyUnsigned(found) {
				err = &Error{CodeSignatureMissing, input}
			}
			return docs[0].Pages, err
		},
		make: func(s session, _ []Document, stage string, w *Written) error {
			if err := s.scripted("sign.js", w, fileArg(input), stage, certificate, passwordFile); err != nil {
				return err
			}
			found, err := s.signatures(stage)
			if err != nil {
				return err
			}
			for _, one := range found {
				if !one.Signed || !one.Intact {
					return &Error{CodeOutputInvalid, to.Path}
				}
			}
			return s.reopen(stage, w)
		},
	})
}
