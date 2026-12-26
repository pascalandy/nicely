package client

import (
	"context"
	"errors"
	"io"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/pascalandy/nicely/sdk/provider"
)

// DecodeRequest describes one WAV or raw file to make. Format is wav or raw.
type DecodeRequest struct {
	Input, Format string
	Target
	Rate, Gain, PacketLoss   string
	Stereo, NoDither, Floats bool
}

// Decoded describes the checked sound.
type Decoded struct {
	Size, Frames         int64
	Links                int
	Channels, Rate, Bits int
	Peak                 float64
	// Messages holds what opusdec said of a file that it made.
	Messages []string
}

func (r DecodeRequest) args() ([]string, error) {
	args := []string{"--quiet"}
	for _, f := range []struct {
		flag, value string
		low, high   float64
	}{{"gain", r.Gain, -128, 127}, {"packet-loss", r.PacketLoss, 0, 100}} {
		if f.value == "" {
			continue
		}
		if _, err := number(f.flag, f.value, f.low, f.high); err != nil {
			return nil, err
		}
		args = append(args, "--"+f.flag+"="+f.value)
	}
	if r.Rate != "" {
		if _, err := whole("rate", r.Rate, 8000, 192000); err != nil {
			return nil, err
		}
	}
	isWAV := strings.EqualFold(filepath.Ext(r.Output), ".wav")
	switch r.Format {
	case "wav":
		args = append(args, "--force-wav")
	case "raw":
		if isWAV {
			return nil, usage("format", "opusdec writes a header in each .wav file")
		}
	default:
		return nil, usage("format", "%s is not wav or raw", r.Format)
	}
	for name, set := range map[string]bool{"force-stereo": r.Stereo, "no-dither": r.NoDither, "float": r.Floats} {
		if set {
			args = append(args, "--"+name)
		}
	}
	slices.Sort(args)
	return args, nil
}

// inspectOpus checks each page, because opusdec skips a gap with exit 0 and refuses a file without a cause.
func inspectOpus(path string) (links []*Link, err error) {
	err = verifyFile(path, func(r io.Reader) error {
		links, err = readOpus(r, false)
		return err
	})
	for _, l := range links {
		// opusdec has no speaker layout for other families.
		if l.Family > 1 || l.Channels > 8 || l.Family == 0 && l.Channels > 2 {
			err = errUnsupported
		}
	}
	if errors.Is(err, errUnsupported) {
		return nil, &FileError{CodeFormatUnsupported, path, "decode"}
	}
	return links, mapAudio(path, err)
}

// plan gives the sound that opusdec makes of the links.
func (r DecodeRequest) plan(links []*Link) (Decoded, error) {
	d := Decoded{Links: len(links), Bits: 16}
	if r.Floats {
		d.Bits = 32
	}
	for i, l := range links {
		rate := l.Rate
		if rate < 8000 || rate > 192000 {
			rate = 48000
		}
		if i == 0 {
			d.Channels, d.Rate = l.Channels, rate
		}
		if rate != d.Rate {
			d.Rate = 48000
		}
		if l.Channels != d.Channels {
			d.Channels = 2
		}
	}
	if r.Stereo {
		d.Channels = 2
	}
	if r.Rate != "" {
		d.Rate, _ = strconv.Atoi(r.Rate)
	}
	for _, l := range links {
		d.Frames += l.Length * int64(d.Rate) / 48000
	}
	if d.Frames == 0 {
		return d, &FileError{CodeInputInvalid, r.Input, "empty"}
	}
	d.Size = d.Frames * int64(d.Channels*d.Bits/8)
	if r.Format == "wav" && d.Size >= 1<<31-1 {
		return d, usage("wav_size", "the sound needs %d bytes, and a WAV file of opusdec holds less than 2 GB", d.Size)
	}
	return d, nil
}

// Decode makes one WAV or raw file with opusdec.
func (c Client) Decode(ctx context.Context, call provider.Call, r DecodeRequest) (Decoded, error) {
	if err := checkInput(r.Input); err != nil {
		return Decoded{}, err
	}
	args, err := r.args()
	if err != nil {
		return Decoded{}, err
	}
	if err := r.free(r.Input); err != nil {
		return Decoded{}, err
	}
	if err := c.check(ctx, call, decoder); err != nil {
		return Decoded{}, err
	}
	links, err := inspectOpus(r.Input)
	if err != nil {
		return Decoded{}, err
	}
	res, err := r.plan(links)
	if err != nil {
		return res, err
	}
	var packets, bytes int64
	for _, l := range links {
		packets, bytes = packets+l.Packets, bytes+l.Bytes
	}
	args = append(args, "--rate="+strconv.Itoa(res.Rate))
	size, err := r.write(job{
		run: func(output, ranges string) (err error) {
			all := slices.Clone(args)
			if ranges != "" {
				all = append(all, "--save-range="+ranges)
			}
			res.Messages, err = c.run(ctx, call, decoder, r.Input, append(all, "--", local(r.Input), output))
			return err
		},
		verify: func(file io.Reader) (err error) {
			res.Peak, err = readSound(file, res, r.Format == "wav")
			return err
		},
		verifyRanges: func(file io.Reader) error { return readRanges(file, packets, bytes) },
	})
	res.Size = size
	return res, err
}
