package client

import (
	"math"
	"regexp"
	"strconv"
)

// Levels reports whole dBFS measured on the encoded WAV.
type Levels struct {
	Mean, Peak int
	Measured   bool
}

// FFmpeg 9.1 volumedetect prints the two readings shown in sources/probes.txt.
var reading = regexp.MustCompile(`(mean|max)_volume: (-?[0-9]+[.][0-9]+) dB`)

func (s session) measure(path string, levels *Levels) error {
	end, err := s.exec("ffmpeg", "-nostdin", "-hide_banner", "-nostats", "-xerror", "-err_detect", "explode", "-i", path, "-map", "0:a:0", "-af", "volumedetect", "-abort_on", "empty_output", "-f", "null", "-")
	if err != nil {
		return err
	}
	values := map[string]int{}
	for _, m := range reading.FindAllStringSubmatch(string(end.Stderr), -1) {
		v, err := strconv.ParseFloat(m[2], 64)
		if err != nil {
			return errMalformed
		}
		values[m[1]] = int(math.Round(v))
	}
	if len(values) != 2 {
		return errMalformed
	}
	*levels = Levels{Mean: values["mean"], Peak: values["max"], Measured: true}
	return nil
}
