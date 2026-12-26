package client

import (
	"context"
	"regexp"
	"strconv"
	"strings"

	"github.com/pascalandy/nicely/sdk/provider"
)

// Cipher is one data cipher. BlockBits is 0 for a stream cipher.
type Cipher struct {
	Name               string
	KeyBits, BlockBits int
	TLSOnly            bool
	Deprecated         bool
	Disabled           string
}

// Digest is one message digest.
type Digest struct {
	Name string
	Bits int
}

// TLSCipher is one cipher of the control channel. OpenSSLName is true when openvpn knows no IANA name.
type TLSCipher struct {
	Name        string
	OpenSSLName bool
}

// TLSCiphers holds both lists, each from the most to the least preferred.
type TLSCiphers struct{ TLS13, TLS12 []TLSCipher }

var (
	cipherLine = regexp.MustCompile(`^([!-~]+)  \((\d+) bit key, (?:stream cipher|(\d+) bit block)(, TLS client/server mode only)?(?:, (disabled [ -~]+))?\)$`)
	digestLine = regexp.MustCompile(`^([!-~]+) (\d+) bit digest size$`)
	tlsLine    = regexp.MustCompile(`^([!-~]+)( \(No IANA name known to OpenVPN, use OpenSSL name\.\))?$`)
	groupLine  = regexp.MustCompile(`^[!-~]+$`)
)

func malformed(list string) error { return &RuntimeError{Reason: "malformed list of " + list} }

func (c Client) list(ctx context.Context, call provider.Call, flag string) (string, error) {
	if err := c.ready(ctx, call); err != nil {
		return "", err
	}
	out, err := c.run(ctx, call, "", flag)
	return string(out), err
}

// lines gives the filled lines of a part, and fails when the output stops inside of a line.
func lines(part string) ([]string, bool) {
	if !strings.HasSuffix(part, "\n") {
		return nil, false
	}
	var kept []string
	for line := range strings.SplitSeq(part, "\n") {
		if strings.TrimSpace(line) != "" {
			kept = append(kept, line)
		}
	}
	return kept, true
}

// Ciphers lists the data ciphers.
func (c Client) Ciphers(ctx context.Context, call provider.Call) ([]Cipher, error) {
	out, err := c.list(ctx, call, "--show-ciphers")
	if err != nil {
		return nil, err
	}
	_, body, introduced := strings.Cut(out, "\n\n")
	current, old, split := strings.Cut(body, "\nThe following ciphers have a block size of less than 128 bits, \nand are therefore deprecated.  Do not use unless you have to.\n")
	if !introduced || !split || !strings.HasSuffix(old, "\n\n") {
		return nil, malformed("ciphers")
	}
	var found []Cipher
	for i, part := range []string{current, old} {
		rows, whole := lines(part)
		if !whole {
			return nil, malformed("ciphers")
		}
		for _, row := range rows {
			m := cipherLine.FindStringSubmatch(row)
			if m == nil {
				return nil, malformed("ciphers")
			}
			one := Cipher{Name: m[1], TLSOnly: m[4] != "", Deprecated: i == 1, Disabled: m[5]}
			if one.KeyBits, err = strconv.Atoi(m[2]); err != nil {
				return nil, malformed("ciphers")
			}
			if m[3] != "" {
				if one.BlockBits, err = strconv.Atoi(m[3]); err != nil {
					return nil, malformed("ciphers")
				}
			}
			found = append(found, one)
		}
	}
	if len(found) == 0 {
		return nil, malformed("ciphers")
	}
	return found, nil
}

// Digests lists the message digests.
func (c Client) Digests(ctx context.Context, call provider.Call) ([]Digest, error) {
	out, err := c.list(ctx, call, "--show-digests")
	if err != nil {
		return nil, err
	}
	_, body, introduced := strings.Cut(out, "\n\n")
	rows, whole := lines(body)
	if !introduced || !whole || len(rows) == 0 || !strings.HasSuffix(body, "\n\n") {
		return nil, malformed("digests")
	}
	found := make([]Digest, len(rows))
	for i, row := range rows {
		m := digestLine.FindStringSubmatch(row)
		if m == nil {
			return nil, malformed("digests")
		}
		bits, err := strconv.Atoi(m[2])
		if err != nil {
			return nil, malformed("digests")
		}
		found[i] = Digest{Name: m[1], Bits: bits}
	}
	return found, nil
}

// TLSCiphers lists the ciphers of the control channel.
func (c Client) TLSCiphers(ctx context.Context, call provider.Call) (TLSCiphers, error) {
	out, err := c.list(ctx, call, "--show-tls")
	if err != nil {
		return TLSCiphers{}, err
	}
	head, body, split := strings.Cut(out, "\nFor TLS 1.2 and older (--tls-cipher):\n")
	old, _, ended := strings.Cut(body, "\nNote: ")
	// A crypto library without TLS 1.3 gives no first list. Then only the title stands before the second one.
	title, current, _ := strings.Cut(head, "\nFor TLS 1.3 and newer (--tls-ciphersuites):\n")
	if !split || !ended || !strings.HasPrefix(title, "Available TLS Ciphers") || strings.Contains(strings.TrimSpace(title), "\n") {
		return TLSCiphers{}, malformed("TLS ciphers")
	}
	var found TLSCiphers
	for _, part := range []struct {
		text string
		into *[]TLSCipher
	}{{current, &found.TLS13}, {old, &found.TLS12}} {
		for row := range strings.SplitSeq(part.text, "\n") {
			if row == "" {
				continue
			}
			m := tlsLine.FindStringSubmatch(row)
			if m == nil {
				return TLSCiphers{}, malformed("TLS ciphers")
			}
			*part.into = append(*part.into, TLSCipher{Name: m[1], OpenSSLName: m[2] != ""})
		}
	}
	if len(found.TLS13)+len(found.TLS12) == 0 {
		return TLSCiphers{}, malformed("TLS ciphers")
	}
	return found, nil
}

// Groups lists the elliptic curves.
func (c Client) Groups(ctx context.Context, call provider.Call) ([]string, error) {
	out, err := c.list(ctx, call, "--show-groups")
	if err != nil {
		return nil, err
	}
	_, body, split := strings.Cut(out, "\nAvailable Elliptic curves/groups:\n")
	rows, whole := lines(body)
	if !split || !whole || len(rows) == 0 {
		return nil, malformed("groups")
	}
	for _, row := range rows {
		if !groupLine.MatchString(row) {
			return nil, malformed("groups")
		}
	}
	return rows, nil
}
