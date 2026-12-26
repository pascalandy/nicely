package client

import (
	"bytes"
	"context"
	"encoding/base64"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// Logo is what stands beside a report. An empty Type is the logo of the
// distribution, or the built-in logo that Source names.
type Logo struct {
	Type, Source string
	// Width and Height count terminal cells. Zero lets fastfetch choose.
	Width, Height int
}

const (
	logoBuiltin     = "builtin"
	logoSmall       = "small"
	logoSpin        = "spin"
	logoNone        = "none"
	logoRaw         = "raw"
	logoKittyDirect = "kitty-direct"
	logoChafa       = "chafa"
	logoLimit       = 32_000_000
	// MaxCells bounds the width and the height of a logo.
	MaxCells = 500
)

var (
	namedLogos = []string{logoBuiltin, logoSmall, logoSpin}
	fileLogos  = []string{"file", "file-raw"}
	textLogos  = []string{"data", "data-raw"}
	// imageStarts holds how each image protocol starts in the output. A raw image and the characters of chafa have none.
	imageStarts = map[string]string{
		logoRaw: "", logoChafa: "", "sixel": "\x1bP", "kitty": "\x1b_G", logoKittyDirect: "\x1b_G", "iterm": "\x1b]1337;File=",
	}
	// sizedLogos give fastfetch no size of their own.
	sizedLogos = []string{logoRaw, logoKittyDirect, "iterm"}
)

// IsImage reports whether the logo is drawn from an image file, which needs a terminal.
func (l Logo) IsImage() bool {
	_, image := imageStarts[l.Type]
	return image
}

// logoArgs checks a logo, and returns the arguments and the text that proves an
// image in the output. fastfetch falls back to another logo without an error, so
// each source is checked first.
func (c Client) logoArgs(ctx context.Context, s scratch, l Logo) (args []string, proof []byte, err error) {
	if (l.Width != 0 || l.Height != 0) && !l.IsImage() {
		return nil, nil, Usage("logo_size", l.Type)
	}
	if l.Type == "" && strings.EqualFold(l.Source, logoNone) {
		l = Logo{Type: logoNone}
	}
	if l.Type == "" && l.Source != "" {
		l.Type = logoBuiltin
	}
	if l.Type == "" {
		return nil, nil, nil
	}
	if slices.Contains(textLogos, l.Type) && strings.HasPrefix(l.Source, "-") {
		// fastfetch would read the text as a flag. The text of a config has no such limit.
		return nil, nil, Usage("logo_text", l.Source)
	}
	source, proof, err := c.logoSource(ctx, s, l)
	if err != nil {
		return nil, nil, err
	}
	args = []string{"--logo-type", l.Type}
	if source != "" {
		args = append(args, "--logo", source)
	}
	if l.IsImage() {
		args = append(args, "--logo-cache", "false")
	}
	if l.Width > 0 {
		args = append(args, "--logo-width", strconv.Itoa(l.Width))
	}
	if l.Height > 0 {
		args = append(args, "--logo-height", strconv.Itoa(l.Height))
	}
	return args, proof, nil
}

// logoSource checks the source of a logo, and returns the one that fastfetch gets.
func (c Client) logoSource(ctx context.Context, s scratch, l Logo) (source string, proof []byte, err error) {
	source = l.Source
	switch {
	case l.Type == logoNone && source != "":
		err = Usage("logo_none", source)
	case slices.Contains(namedLogos, l.Type):
		if source != "" {
			err = c.checkLogoName(ctx, l)
		}
	case slices.Contains(textLogos, l.Type):
		if source == "" || strings.Contains(source, "\x00") {
			err = Usage("logo_text", source)
		}
	case slices.Contains(fileLogos, l.Type), l.IsImage():
		return logoFile(s, l)
	}
	return source, proof, err
}

func (c Client) checkLogoName(ctx context.Context, l Logo) error {
	logos, err := c.Logos(ctx)
	if err != nil {
		return err
	}
	known := func(name string) bool {
		return slices.ContainsFunc(logos, func(o LogoName) bool { return o.matches(name) })
	}
	switch {
	case !known(l.Source):
		return unknownLogo(l.Source)
	case l.Type == logoSmall && !known(l.Source+"_small"):
		return &Error{Code: CodeLogoInvalid, Reason: "no_small_logo", Value: l.Source}
	}
	return nil
}

// logoFile copies the file into s, because fastfetch expands variables and
// wildcards in a path. The terminal reads the file of a kitty-direct logo later,
// so that one keeps its own path.
func logoFile(s scratch, l Logo) (string, []byte, error) {
	if l.Source == "" {
		return "", nil, Usage("logo_source", l.Type)
	}
	data, err := readInput(l.Source, logoLimit)
	if err != nil {
		return "", nil, err
	}
	invalid := &Error{Code: CodeLogoInvalid, Reason: "logo_file", Value: l.Source}
	if !l.IsImage() {
		if len(data) == 0 || bytes.IndexByte(data, 0) >= 0 {
			return "", nil, invalid
		}
		path, err := s.write("logo.txt", data)
		return path, nil, err
	}
	if !isWholeImage(data) {
		return "", nil, &Error{Code: CodeLogoInvalid, Reason: "logo_image", Value: l.Source}
	}
	if slices.Contains(sizedLogos, l.Type) && (l.Width == 0 || l.Height == 0) {
		return "", nil, Usage("logo_needs_size", l.Type)
	}
	switch l.Type {
	case logoKittyDirect:
		resolved, err := filepath.EvalSymlinks(l.Source)
		if err == nil {
			resolved, err = filepath.Abs(resolved)
		}
		if err != nil {
			return "", nil, inputError(err, l.Source)
		}
		if strings.ContainsAny(resolved, "$*?[]{}~\\`\"'()|&;<>") {
			return "", nil, Usage("logo_path", l.Source)
		}
		return resolved, []byte(base64.StdEncoding.EncodeToString([]byte(resolved))), nil
	case logoRaw:
		path, err := s.write("logo.img", data)
		return path, data, err
	}
	path, err := s.write("logo.img", data)
	return path, []byte(imageStarts[l.Type]), err
}
