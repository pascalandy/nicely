package client

import (
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// EncodeOptions holds the values of the caller. An empty text leaves the choice to opusenc.
type EncodeOptions struct {
	Raw, RawBigEndian                bool
	RawBits, RawRate, RawChannels    string
	IgnoreLength                     bool
	Bitrate, RateMode, Signal        string
	Complexity, FrameSize            string
	ExpectLoss, Downmix, MaxDelay    string
	NoPhaseInversion                 bool
	Tags                             []string
	Pictures                         []string
	Padding, Serial                  string
	DiscardComments, DiscardPictures bool
}

func whole(flag, value string, low, high int) (int, error) {
	n, err := strconv.Atoi(value)
	if err != nil || n < low || n > high {
		return 0, usage(strings.ReplaceAll(flag, "-", "_"), "--%s %s is not a whole number from %d to %d", flag, value, low, high)
	}
	return n, nil
}

func number(flag, value string, low, high float64) (float64, error) {
	n, err := strconv.ParseFloat(value, 64)
	if err != nil || math.IsNaN(n) || n < low || n > high {
		return 0, usage(strings.ReplaceAll(flag, "-", "_"), "--%s %s is not a number from %g to %g", flag, value, low, high)
	}
	return n, nil
}

// raw gives the layout of samples without a header. The defaults are those of opusenc.
func (o EncodeOptions) raw() (bits, rate, channels int, err error) {
	bits, rate, channels = 16, 48000, 2
	if o.RawBits != "" {
		if bits, err = whole("raw-bits", o.RawBits, 8, 24); err != nil || bits%8 != 0 {
			return 0, 0, 0, usage("raw_bits", "--raw-bits %s is not 8, 16, or 24", o.RawBits)
		}
	}
	if o.RawRate != "" {
		if rate, err = whole("raw-rate", o.RawRate, 100, 768000); err != nil {
			return 0, 0, 0, err
		}
	}
	if o.RawChannels != "" {
		if channels, err = whole("raw-channels", o.RawChannels, 1, 255); err != nil {
			return 0, 0, 0, err
		}
	}
	if bits == 24 && o.RawBigEndian {
		return 0, 0, 0, usage("raw_big_endian", "opusenc cannot read big-endian samples of 24 bits")
	}
	return bits, rate, channels, nil
}

func (o EncodeOptions) rawSource(size int64) (Source, error) {
	bits, rate, channels, err := o.raw()
	if err != nil {
		return Source{}, err
	}
	frame := int64(channels * bits / 8)
	if size%frame != 0 {
		return Source{}, usage("raw_layout", "%d bytes are no whole number of samples with %d bits and %d channels", size, bits, channels)
	}
	return Source{Format: "raw", Channels: channels, Rate: rate, Frames: size / frame}, nil
}

// check refuses values before opusenc starts, because it reads "abc" as 0 and lowers a high bitrate in silence.
func (o EncodeOptions) check() error {
	if o.Raw {
		if _, _, _, err := o.raw(); err != nil {
			return err
		}
		if o.IgnoreLength {
			return usage("ignore_length", "--ignore-length works only with a WAV file")
		}
	} else if o.RawBits+o.RawRate+o.RawChannels != "" || o.RawBigEndian {
		return usage("raw", "the options --raw-* need --raw")
	}
	for _, f := range []struct {
		flag, value string
		low, high   int
	}{{"complexity", o.Complexity, 0, 10}, {"expect-loss", o.ExpectLoss, 0, 100}, {"padding", o.Padding, 0, 1 << 24}, {"serial", o.Serial, 0, math.MaxInt32}} {
		if f.value == "" {
			continue
		}
		if _, err := whole(f.flag, f.value, f.low, f.high); err != nil {
			return err
		}
	}
	if o.MaxDelay != "" {
		if _, err := number("max-delay", o.MaxDelay, 0, 1000); err != nil {
			return err
		}
	}
	for _, f := range []struct {
		flag, value string
		values      []string
	}{{"rate_mode", o.RateMode, []string{"vbr", "cvbr", "cbr"}}, {"signal", o.Signal, []string{"music", "speech"}}, {"downmix", o.Downmix, []string{"mono", "stereo"}}, {"frame_size", o.FrameSize, []string{"2.5", "5", "10", "20", "40", "60"}}} {
		if f.value != "" && !slices.Contains(f.values, f.value) {
			return usage(f.flag, "%s is not one of %s", f.value, strings.Join(f.values, ", "))
		}
	}
	return checkTags(o.Tags)
}

// fit checks the options that depend on the number of channels.
func (o EncodeOptions) fit(s Source) error {
	channels := s.Channels
	switch {
	case o.Downmix == "mono":
		channels = 1
	case o.Downmix == "stereo" && channels > 8:
		return usage("downmix", "opusenc mixes more than 8 channels only to mono")
	case o.Downmix == "stereo":
		channels = min(channels, 2)
	}
	if o.Bitrate == "" {
		return nil
	}
	_, err := number("bitrate", o.Bitrate, 6, 256*float64(channels))
	return err
}

// ownTags are the tags with an option of their own.
var ownTags = []string{"title", "artist", "album", "tracknumber", "genre", "date"}

var (
	dates  = []string{"2006", "2006-01", "2006-01-02"}
	tracks = regexp.MustCompile(`^[0-9]+(/[0-9]+)?$`)
)

// checkTags checks NAME=value texts. The names of the Vorbis comments are printable ASCII.
func checkTags(tags []string) error {
	for _, tag := range tags {
		name, value, found := strings.Cut(tag, "=")
		if !found || name == "" || strings.ContainsFunc(name, func(r rune) bool { return r < ' ' || r > '}' }) {
			return usage("comment", "%q is not NAME=value", tag)
		}
		if strings.EqualFold(name, "METADATA_BLOCK_PICTURE") {
			return usage("picture_tag", "%s holds a picture", name)
		}
		if !utf8.ValidString(value) {
			return usage("comment", "the value of %s is not UTF-8 text", name)
		}
		if name == "tracknumber" && !tracks.MatchString(value) {
			return usage("track_number", "%q is not a track number", value)
		}
		isDate := func(layout string) bool { _, err := time.Parse(layout, value); return err == nil }
		if name == "date" && !slices.ContainsFunc(dates, isDate) {
			return usage("date", "%q is not a date", value)
		}
	}
	return nil
}

func (o EncodeOptions) args() []string {
	var args []string
	add := func(name, value string) {
		if value != "" {
			args = append(args, "--"+name+"="+value)
		}
	}
	on := func(name string, set bool) {
		if set {
			args = append(args, "--"+name)
		}
	}
	on("raw", o.Raw)
	add("raw-bits", o.RawBits)
	add("raw-rate", o.RawRate)
	add("raw-chan", o.RawChannels)
	if o.RawBigEndian {
		add("raw-endianness", "1")
	}
	on("ignorelength", o.IgnoreLength)
	add("bitrate", o.Bitrate)
	on(map[string]string{"vbr": "vbr", "cvbr": "cvbr", "cbr": "hard-cbr"}[o.RateMode], o.RateMode != "")
	on(o.Signal, o.Signal != "")
	add("comp", o.Complexity)
	add("framesize", o.FrameSize)
	add("expect-loss", o.ExpectLoss)
	on("downmix-"+o.Downmix, o.Downmix != "")
	on("no-phase-inv", o.NoPhaseInversion)
	add("max-delay", o.MaxDelay)
	for _, tag := range o.Tags {
		if name, value, _ := strings.Cut(tag, "="); slices.Contains(ownTags, name) {
			args = append(args, "--"+name+"="+value)
			continue
		}
		add("comment", tag)
	}
	add("padding", o.Padding)
	on("discard-comments", o.DiscardComments)
	on("discard-pictures", o.DiscardPictures)
	add("serial", o.Serial)
	return args
}
