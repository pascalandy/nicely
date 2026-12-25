package client

import (
	"regexp"
	"strings"
)

// Signature is the check of one signature. Intact means that the signed bytes and the signature itself are right.
type Signature struct {
	Kind   string `json:"kind"`
	Intact bool   `json:"intact"`
	Status string `json:"status"`
	Reason string `json:"reason"`
	Signed string `json:"signed"`
	Signer string `json:"signer"`
	broken bool
}

var (
	signatureStart = regexp.MustCompile(`^\d+:$`)
	signaturePart  = regexp.MustCompile(`^ {2,4}([A-Z][A-Za-z ]+): +(.+)$`)
)

// Signatures checks each signature without the network. It says nothing about a revoked certificate.
// pdfcpu exits 0 for a changed document, so the client refuses a signature that is not intact.
func (c *Client) Signatures(path string) ([]Signature, error) {
	d, err := c.Open(path)
	if err != nil {
		return nil, err
	}
	r, err := c.must(path, line([]string{"signatures", "validate", "--all", "--full"}, nil, d.link)...)
	if err != nil {
		return nil, err
	}
	var found []Signature
	var parts map[string]string
	finish := func() error {
		if parts == nil {
			return nil
		}
		last := &found[len(found)-1]
		last.Status, last.Reason, last.Signed, last.Signer = parts["Status"], parts["Reason"], parts["Signed"], parts["Subject"]
		if last.Signer == "" {
			last.Signer = parts["Signer name"]
		}
		last.Intact = parts["Cryptographic signature"] == "authenticated" && parts["Signed content digest"] == "verified" && parts["Document modified"] == "false"
		if last.Status == "" || parts["Signed content digest"] == "" {
			return broken("pdfcpu signatures validate")
		}
		last.broken = !last.Intact || last.Status == "signature is invalid"
		return nil
	}
	lines := strings.Split(string(r.stdout), "\n")
	for i, text := range lines {
		if signatureStart.MatchString(text) && i+1 < len(lines) {
			if err := finish(); err != nil {
				return nil, err
			}
			found, parts = append(found, Signature{Kind: strings.TrimSpace(lines[i+1])}), map[string]string{}
			continue
		}
		if m := signaturePart.FindStringSubmatch(text); m != nil && parts != nil && parts[m[1]] == "" {
			parts[m[1]] = strings.TrimSpace(m[2])
		}
	}
	if err := finish(); err != nil {
		return nil, err
	}
	if len(found) == 0 {
		return nil, broken("pdfcpu signatures validate")
	}
	for _, s := range found {
		if s.broken {
			return nil, fail(CodeSignature, path)
		}
	}
	return found, nil
}

// RemoveSignatures drops every signature.
func (c *Client) RemoveSignatures(e Edit) (Written, error) {
	return c.edit(e.Target, e.Source, nil, func(d Doc, out string) ([]string, error) {
		return line([]string{"signatures", "remove"}, nil, d.link, out), nil
	}, func(w *Written) error {
		if w.Doc.Info.Signatures {
			return broken("signatures of the new PDF")
		}
		return samePages(w)
	})
}
