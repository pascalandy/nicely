package client

import (
	"context"
	"errors"
	"io"
	"slices"
	"strconv"
	"strings"

	"github.com/pascalandy/nicely/sdk/provider"
)

// EncodeRequest describes one Opus file to make.
type EncodeRequest struct {
	Input string
	Target
	EncodeOptions
}

// Encoded describes the checked Opus file.
type Encoded struct {
	Size   int64
	Source Source
	// Messages holds what opusenc said of a file that it made.
	Messages []string
	Link
}

// Pictures counts the pictures in the tags.
func (l Link) Pictures() (count int) {
	for _, c := range l.Comments {
		if strings.HasPrefix(strings.ToUpper(c), "METADATA_BLOCK_PICTURE=") {
			count++
		}
	}
	return count
}

// Encode makes one Opus file with opusenc.
func (c Client) Encode(ctx context.Context, call provider.Call, r EncodeRequest) (Encoded, error) {
	if err := checkInput(r.Input); err != nil {
		return Encoded{}, err
	}
	if err := r.check(); err != nil {
		return Encoded{}, err
	}
	specs, paths, err := r.pictures()
	if err != nil {
		return Encoded{}, err
	}
	if err := r.free(append(paths, r.Input)...); err != nil {
		return Encoded{}, err
	}
	if err := c.check(ctx, call, encoder); err != nil {
		return Encoded{}, err
	}
	var res Encoded
	if res.Source, err = inspectSource(r.Input, r.EncodeOptions); err != nil {
		if errors.Is(err, errUnsupported) {
			return res, &FileError{CodeFormatUnsupported, r.Input, "encode"}
		}
		return res, mapAudio(r.Input, err)
	}
	if err := r.fit(res.Source); err != nil {
		return res, err
	}
	args := append([]string{"--quiet"}, append(r.args(), specs...)...)
	res.Size, err = r.write(job{
		run: func(output, ranges string) (err error) {
			all := slices.Clone(args)
			if ranges != "" {
				all = append(all, "--save-range="+ranges)
			}
			res.Messages, err = c.run(ctx, call, encoder, r.Input, append(all, "--", local(r.Input), output))
			return err
		},
		verify: func(file io.Reader) error {
			links, err := readOpus(file, true)
			if err != nil || len(links) != 1 {
				return errDrift
			}
			res.Link = *links[0]
			return r.compare(res)
		},
		verifyRanges: func(file io.Reader) error { return readRanges(file, res.Packets, res.Bytes) },
	})
	return res, err
}

// compare checks the promises of the call against the file.
func (r EncodeRequest) compare(res Encoded) error {
	if s := res.Source; s.Frames >= 0 {
		if gap := res.Length - s.length(); gap < -1 || gap > 1 {
			return &FileError{CodeInputInvalid, r.Input, "damaged"}
		}
	}
	if res.Length < 1 {
		return &FileError{CodeInputInvalid, r.Input, "damaged"}
	}
	left := slices.Clone(res.Comments)
	for _, tag := range r.Tags {
		at := slices.Index(left, tag)
		if at < 0 {
			return errDrift
		}
		left = slices.Delete(left, at, at+1)
	}
	switch {
	case res.Rate != res.Source.Rate, res.Channels > res.Source.Channels, res.Pictures() < len(r.Pictures):
		return errDrift
	case r.Serial != "" && r.Serial != strconv.FormatUint(uint64(res.Serial), 10):
		return errDrift
	case r.Downmix == "mono" && res.Channels != 1, r.Downmix == "stereo" && res.Channels > 2:
		return errDrift
	}
	return nil
}
