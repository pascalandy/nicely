package client

import (
	"encoding/binary"
	"math"
	"os"
	"regexp"
	"strconv"

	"github.com/pascalandy/nicely/sdk/platform"
)

type Levels struct {
	Mean, Peak                int
	Measured                  bool
	Gain256, Span             int
	gain, truePeak, trackPeak float64
}

// A WAV decoder can accept EOF before the declared RIFF or subchunk boundary.
func completeRIFF(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer func() { _ = f.Close() }()
	var h [12]byte
	n, _ := f.ReadAt(h[:], 0)
	if n < 4 || string(h[:4]) != "RIFF" {
		return true
	}
	info, err := f.Stat()
	if n != 12 || err != nil {
		return false
	}
	riffSize := int64(binary.LittleEndian.Uint32(h[4:8]))
	if riffSize < 4 {
		return false
	}
	riffEnd := riffSize + 8
	if riffEnd > info.Size() {
		return false
	}
	if string(h[8:12]) != "WAVE" {
		return true
	}
	if riffEnd != info.Size() {
		return false
	}
	var hasFmt, hasData bool
	var ch [8]byte
	for offset := int64(12); offset < riffEnd; {
		if riffEnd-offset < 8 {
			return false
		}
		if _, err := f.ReadAt(ch[:], offset); err != nil {
			return false
		}
		size := int64(binary.LittleEndian.Uint32(ch[4:8]))
		next := offset + 8 + size
		if next > riffEnd {
			return false
		}
		switch string(ch[:4]) {
		case "fmt ":
			if size < 16 {
				return false
			}
			hasFmt = true
		case "data":
			if size == 0 {
				return false
			}
			hasData = true
		}
		if size%2 == 1 && next < riffEnd {
			next++
		}
		offset = next
	}
	return hasFmt && hasData
}

type meter struct{ peak, rms, lufs, seconds float64 }

// sources/probes.txt records FFmpeg's overall astats and EBU summary.
var (
	readings = regexp.MustCompile(`(?m)^\[Parsed_astats_[^\]]+\] (Peak level dB|RMS level dB): (-?[0-9.]+)$|^\s*I:\s+(-?[0-9.]+) LUFS$`)
	duration = regexp.MustCompile(`(?m)^out_time_us=([0-9]+)$`)
)

func (s session) measure(path string, dual bool) (meter, error) {
	var m meter
	filter := "asetpts=N/SR/TB,astats=measure_perchannel=none:measure_overall=Peak_level+RMS_level,ebur128=framelog=verbose:dualmono=" + strconv.FormatBool(dual)
	end, err := s.exec("ffmpeg", "-nostdin", "-hide_banner", "-nostats", "-stats_period", "86400", "-progress", "pipe:1", "-xerror", "-err_detect", "explode", "-i", platform.FileArg(path), "-map", "0:a:0", "-af", filter, "-abort_on", "empty_output", "-shortest", "-f", "null", "-")
	if err != nil {
		return m, err
	}
	values := map[string]*float64{"Peak level dB": &m.peak, "RMS level dB": &m.rms, "": &m.lufs}
	for _, match := range readings.FindAllStringSubmatch(string(end.Stderr), -1) {
		ptr := values[match[1]]
		v, e := strconv.ParseFloat(match[2]+match[3], 64)
		if ptr == nil || e != nil {
			return m, errMalformed
		}
		*ptr = v
		delete(values, match[1])
	}
	times := duration.FindAllStringSubmatch(string(end.Stdout), -1)
	if len(values) != 0 || len(times) == 0 {
		return m, errMalformed
	}
	us, err := strconv.ParseInt(times[len(times)-1][1], 10, 64)
	if err != nil || us <= 0 {
		return m, errMalformed
	}
	m.seconds = float64(us) / 1e6
	return m, nil
}

func (s session) verifyTrack(r Request, path string, source meter, target float64) error {
	if !completeRIFF(path) {
		return errMalformed
	}
	m, err := s.measure(path, r.Setting == "audiobook")
	if err != nil {
		return err
	}
	if math.Abs(m.seconds-source.seconds) > .01 {
		return errMalformed
	}
	actual := m.lufs
	switch r.Mode {
	case "peak", "album":
		actual = m.peak
	case "rms":
		actual = m.rms
	case "preset":
		target = map[string]float64{"podcast": -16, "broadcast": -23, "audiobook": -18, "night-mode": -20, "streaming-video": -14, "music": -20}[r.Setting]
		if r.Setting == "music" {
			actual = m.rms
		}
	}
	if math.Abs(actual-target) > .5 {
		return errMalformed
	}
	r.Levels.Mean = int(math.Round(m.rms))
	r.Levels.Peak = int(math.Round(m.peak))
	r.Levels.trackPeak = m.peak
	r.Levels.Measured = r.Mode != "album"
	return nil
}
