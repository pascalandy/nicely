package client

import (
	"bytes"
	"image/png"
	"math"
	"os"
	"regexp"
	"strconv"
	"strings"
)

// noiseProfile measures the noise of a quiet part.
func noiseProfile(r Request) (task, error) {
	t := task{make: func(s *session, list []loaded, f *File) (map[string]any, error) {
		in := list[0]
		if err := s.quiet(append(in.args(in.name), "-n", "noiseprof", f.private)...); err != nil {
			return nil, err
		}
		data, err := os.ReadFile(f.private)
		if err != nil {
			return nil, err
		}
		bands, channels := 0, 0
		for line := range strings.Lines(string(data)) {
			head, values, ok := strings.Cut(line, ": ")
			if !ok || head != "Channel "+strconv.Itoa(channels) {
				return nil, drift("noise profile")
			}
			channels++
			bands = strings.Count(values, ",") + 1
		}
		if channels != in.Channels {
			return nil, drift("noise profile")
		}
		return map[string]any{"channels": channels, "bands": bands}, nil
	}}
	return t, r.sources(&t)
}

// quiet runs a chain that gives no audio.
func (s *session) quiet(args ...string) error {
	rep, err := s.sox(args...)
	if err != nil {
		return err
	}
	return mapRun(rep)
}

var pictureOptions = []struct {
	name, option string
	check        func(string) bool
}{
	{"width", "-x", integer(100, 20_000)},
	{"height", "-y", integer(64, 2_000)},
	{"range", "-z", integer(20, 180)},
	{"start", "-S", number(0, maxSeconds)},
	{"seconds", "-d", number(0.01, maxSeconds)},
	{"window", "-w", func(v string) bool {
		return strings.Contains(" Hann Hamming Bartlett Rectangular Kaiser Dolph ", " "+v+" ")
	}},
	{"title", "-t", func(v string) bool {
		return len(v) <= 200 && strings.IndexFunc(v, func(r rune) bool { return r < ' ' }) < 0
	}},
	{"monochrome", "-m", nil},
	{"light", "-l", nil},
	{"raw", "-r", nil},
	{"logarithmic", "-L", nil},
}

func spectrogram(r Request) (task, error) {
	t := task{}
	var options []string
	for _, o := range pictureOptions {
		value, set := r.Flags[o.name]
		switch {
		case !set:
		case o.check == nil:
			if value == "true" {
				options = append(options, o.option)
			}
		case !o.check(value):
			return t, invalid("picture", "--%s is out of range", o.name)
		default:
			options = append(options, o.option, value)
		}
	}
	start, _ := strconv.ParseFloat(r.Flags["start"], 64)
	t.make = func(s *session, list []loaded, f *File) (map[string]any, error) {
		in := list[0]
		if start >= in.Seconds() {
			return nil, invalid("start", "the audio lasts %g s", in.Seconds())
		}
		args := append(in.args(in.name), "-n", "spectrogram", "-o", f.private)
		if err := s.quiet(append(args, options...)...); err != nil {
			return nil, err
		}
		return readPicture(f.private)
	}
	return t, r.sources(&t)
}

// readPicture decodes the whole PNG file, and measures it.
func readPicture(path string) (map[string]any, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, drift("spectrogram")
	}
	colors, light := map[[3]uint32]bool{}, 0.0
	area := img.Bounds()
	for y := area.Min.Y; y < area.Max.Y; y++ {
		for x := area.Min.X; x < area.Max.X; x++ {
			r, g, b, _ := img.At(x, y).RGBA()
			colors[[3]uint32{r, g, b}] = true
			light += float64(r + g + b)
		}
	}
	const full = 3 * math.MaxUint16
	return map[string]any{
		"width": area.Dx(), "height": area.Dy(), "colors": len(colors), "brightness": Round(light / full / float64(area.Dx()*area.Dy())),
	}, nil
}

// blockSize is the number of samples that sox transforms together. Each block gives half as many rows.
const blockSize = 4096

var spectrumRow = regexp.MustCompile(`^(\d+\.\d+)  (\d+\.\d+)$`)

// spectrum saves the power of each frequency. sox reads all channels as one row of samples, so the client mixes them first.
func spectrum(r Request) (task, error) {
	t := task{}
	start, blocks := r.Flags["start"], r.Flags["blocks"]
	if start == "" {
		start = "0"
	}
	if blocks == "" {
		blocks = "1"
	}
	if !number(0, maxSeconds)(start) || !integer(1, 100)(blocks) {
		return t, invalid("spectrum", "--start or --blocks is out of range")
	}
	count, _ := strconv.Atoi(blocks)
	from, _ := strconv.ParseFloat(start, 64)
	t.make = func(s *session, list []loaded, f *File) (map[string]any, error) {
		in := list[0]
		if int64(math.Round(from*in.Rate))+int64(count*blockSize) > in.Samples {
			return nil, invalid("spectrum", "the audio has %d samples, and each block needs %d after the start", in.Samples, blockSize)
		}
		const limit = 16_000_000
		args := append(in.args(in.name), "-n", "remix", "-", "trim", start, strconv.Itoa(count*blockSize)+"s", "stat", "-freq")
		ended, rep, err := s.capture(limit, args...)
		if err == nil {
			err = mapRun(rep)
		}
		if err != nil {
			return nil, err
		}
		return saveSpectrum(string(ended.Stderr), count, f.private)
	}
	return t, r.sources(&t)
}

func saveSpectrum(text string, blocks int, path string) (map[string]any, error) {
	const rows = blockSize / 2
	var table strings.Builder
	table.WriteString("block\tfrequency\tpower\n")
	power, hertz, count := make([]float64, rows), make([]float64, rows), 0
	for line := range strings.Lines(text) {
		parts := spectrumRow.FindStringSubmatch(strings.TrimRight(line, "\r\n"))
		if parts == nil {
			continue
		}
		at := count % rows
		h, err1 := strconv.ParseFloat(parts[1], 64)
		p, err2 := strconv.ParseFloat(parts[2], 64)
		if err1 != nil || err2 != nil || (h == 0) != (at == 0) {
			return nil, drift("spectrum")
		}
		hertz[at] = h
		power[at] += p
		table.WriteString(strconv.Itoa(count/rows+1) + "\t" + parts[1] + "\t" + parts[2] + "\n")
		count++
	}
	if count != rows*blocks {
		return nil, drift("spectrum")
	}
	best := 0
	for i := range power {
		if power[i] > power[best] {
			best = i
		}
	}
	return map[string]any{"rows": count, "blocks": blocks, "peak_frequency": hertz[best]}, os.WriteFile(path, []byte(table.String()), 0o600)
}
