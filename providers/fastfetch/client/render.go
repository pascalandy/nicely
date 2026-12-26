package client

import (
	"bytes"
	"context"
	"regexp"
	"slices"
	"strings"
	"unicode"
)

// Style says how a text report looks.
type Style struct {
	Logo Logo
	// Color keeps the color codes of a terminal. An image logo always has them.
	Color bool
	// ShowErrors prints a line for each module that found nothing.
	ShowErrors bool
}

// Render returns the report of a source as fastfetch prints it, and the modules that found nothing.
func (c Client) Render(ctx context.Context, from Source, style Style) ([]byte, []Fact, error) {
	if err := c.check(ctx); err != nil {
		return nil, nil, err
	}
	s, err := newScratch()
	if err != nil {
		return nil, nil, err
	}
	defer s.remove()
	what, err := c.quiet(ctx, s, from)
	if err != nil {
		return nil, nil, err
	}
	logo, proof, err := c.logoArgs(ctx, s, style.Logo)
	if err != nil {
		return nil, nil, err
	}
	missing, drawn, err := c.missing(ctx, what)
	if err != nil {
		return nil, nil, err
	}
	text, err := c.text(ctx, what, style, logo, proof)
	if err == nil {
		err = blank(drawn, string(text))
	}
	if err != nil {
		return nil, nil, err
	}
	return text, missing, nil
}

// text draws the report. Logo and proof come from logoArgs.
func (c Client) text(ctx context.Context, what selected, style Style, logo []string, proof []byte) ([]byte, error) {
	args := append(slices.Clone(logo), what.args...)
	if style.ShowErrors {
		args = append(args, "--show-errors")
	}
	if style.Logo.Type == logoChafa {
		// Characters prove no image. So a run with an empty report first shows the error of the logo, if any.
		_, messages, err := c.draw(ctx, noConfig, append(slices.Clone(logo), "--structure", "break", "--show-errors", "--pipe", "false")...)
		if err != nil {
			return nil, err
		}
		if bytes.Contains(messages, []byte("Logo: ")) {
			return nil, &Error{Code: CodeLogoInvalid, Reason: "chafa_missing", Value: style.Logo.Source}
		}
	}
	if style.Logo.IsImage() {
		out, _, err := c.draw(ctx, what.config, append(args, "--pipe", "false")...)
		if err == nil && !bytes.Contains(out, proof) {
			return nil, &Error{Code: CodeLogoInvalid, Reason: "logo_engine", Value: style.Logo.Source}
		}
		return out, err
	}
	if style.Color {
		return c.run(ctx, what.config, append(args, "--pipe", "false")...)
	}
	out, err := c.run(ctx, what.config, append(args, "--pipe", "true")...)
	return plain(out), err
}

// escapes matches the control sequences of a terminal, such as a color.
var escapes = regexp.MustCompile(`\x1b(?:\[[0-?]*[ -/]*[@-~]|\][^\x07\x1b]*(?:\x07|\x1b\\)|[ -/]*[0-~])`)

// plain drops the codes that fastfetch, or the name of a device, writes into a text without color.
func plain(text []byte) []byte {
	clean := strings.Map(func(r rune) rune {
		if unicode.IsControl(r) && r != '\n' && r != '\t' {
			return -1
		}
		return r
	}, string(escapes.ReplaceAll(bytes.ToValidUTF8(text, []byte("\uFFFD")), nil)))
	return []byte(clean)
}
