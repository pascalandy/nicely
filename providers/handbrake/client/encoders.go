package client

import (
	"context"
	"fmt"
	"strings"
)

type EncoderListResult struct {
	Encoder string   `json:"encoder"`
	Values  []string `json:"values"`
}

func (c *Client) ListEncoderPresets(ctx context.Context, encoder string, verbose *int) (EncoderListResult, error) {
	return c.listEncoderCapability(ctx, "--encoder-preset-list", "--encoder-preset", encoder, verbose)
}

func (c *Client) ListEncoderTunes(ctx context.Context, encoder string, verbose *int) (EncoderListResult, error) {
	res, err := c.listEncoderCapability(ctx, "--encoder-tune-list", "--encoder-tune", encoder, verbose)
	if err != nil {
		return EncoderListResult{}, err
	}
	// intake.toml: HandBrakeCLI lists "none" as a GUI sentinel that fails on CLI encode.
	usable := make([]string, 0, len(res.Values))
	for _, value := range res.Values {
		if value != "none" {
			usable = append(usable, value)
		}
	}
	res.Values = usable
	return res, nil
}

func (c *Client) ListEncoderProfiles(ctx context.Context, encoder string, verbose *int) (EncoderListResult, error) {
	return c.listEncoderCapability(ctx, "--encoder-profile-list", "--encoder-profile", encoder, verbose)
}

func (c *Client) ListEncoderLevels(ctx context.Context, encoder string, verbose *int) (EncoderListResult, error) {
	return c.listEncoderCapability(ctx, "--encoder-level-list", "--encoder-level", encoder, verbose)
}

func (c *Client) listEncoderCapability(ctx context.Context, listFlag, valueFlag, encoder string, verbose *int) (EncoderListResult, error) {
	if err := ValidateChoice("encoder", encoder, ValidVideoEncoders); err != nil {
		return EncoderListResult{}, err
	}
	args := []string{listFlag, encoder}
	if verbose != nil {
		if *verbose < 0 || *verbose > 2 {
			return EncoderListResult{}, &UsageError{
				Name: "handbrake-verbose", HintKey: "range",
				HintData: map[string]any{"Min": "0", "Max": "2"},
				Reason:   "handbrake-verbose must be between 0 and 2",
			}
		}
		args = append(args, fmt.Sprintf("--verbose=%d", *verbose))
	}
	raw, err := c.invoke(ctx, "", modeRead, keepStdout, args...)
	if err != nil {
		return EncoderListResult{}, err
	}
	values, err := parseEncoderList(raw.stderr, valueFlag)
	if err != nil {
		return EncoderListResult{}, err
	}
	return EncoderListResult{Encoder: encoder, Values: values}, nil
}

func parseEncoderList(stderr []byte, valueFlag string) ([]string, error) {
	prefix := "Available " + valueFlag + " values for '"
	text := strings.ReplaceAll(string(stderr), "\r\n", "\n")
	lines := strings.Split(text, "\n")
	found := false
	var values []string
	for _, raw := range lines {
		trimmed := strings.TrimSpace(raw)
		if !found {
			rest, ok := strings.CutPrefix(trimmed, prefix)
			if !ok {
				continue
			}
			// intake.toml: unknown encoders report '(null)' and exit 0 (exit-lies).
			if _, bad := strings.CutPrefix(rest, "(null)'"); bad {
				return nil, &UsageError{
					Name: "encoder", HintKey: "choices",
					HintData: map[string]any{"Choices": ValidVideoEncoders},
					Reason:   "unsupported video encoder",
				}
			}
			found = true
			continue
		}
		if trimmed == "" || trimmed == "HandBrake has exited." {
			break
		}
		if leadingSpaces(raw) == 0 {
			break
		}
		values = append(values, trimmed)
	}
	if !found || len(values) == 0 {
		return nil, malformed("encoder capability list")
	}
	return values, nil
}
