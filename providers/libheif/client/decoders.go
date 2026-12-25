package client

import (
	"context"
	"errors"
	"strings"

	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

// Decoder is one installed decoder of a compression format.
type Decoder struct{ Format, ID, Name string }

// Decoders lists the decoders by compression format. formats counts the formats, also those without a decoder.
func (c Client) Decoders(ctx context.Context, call provider.Call) (list []Decoder, formats int, err error) {
	ended, problem := wrap.Exec(ctx, call, c.program("--list-decoders"))
	if problem != nil {
		return nil, 0, &WrapError{*problem}
	}
	if ended.Exit != 0 {
		return nil, 0, errors.New("heif-dec failed")
	}
	return parseDecoders(string(ended.Stdout))
}

func parseDecoders(text string) (list []Decoder, formats int, err error) {
	format := ""
	for line := range strings.Lines(text) {
		line = strings.TrimRight(line, "\n")
		if entry, found := strings.CutPrefix(line, "- "); found {
			id, title, split := strings.Cut(entry, " = ")
			if !split || id == "" || format == "" {
				return nil, 0, errLog
			}
			list = append(list, Decoder{format, id, title})
			continue
		}
		heading, found := strings.CutSuffix(line, ":")
		if !found || heading == "" {
			return nil, 0, errLog
		}
		format = strings.TrimSuffix(heading, " decoders")
		formats++
	}
	if formats == 0 {
		return nil, 0, errLog
	}
	return list, formats, nil
}
