package client

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/pascalandy/nicely/sdk/platform"
)

// Bind the verified media to the bytes copied by FileOutput.
func (s session) publish(r Request) error {
	var digest []byte
	produce := func(path string) error {
		var err error
		switch r.Mode {
		case "album":
			err = s.album(r, path)
		case "replaygain":
			err = s.tag(r, path)
		default:
			err = s.normalize(r, r.Inputs, []string{path})
			if err == nil {
				var src meter
				src, err = s.measure(r.Inputs[0], false)
				if err == nil {
					target, _ := strconv.ParseFloat(r.Setting, 64)
					err = s.verifyTrack(r, path, src, target)
				}
			}
		}
		if err != nil {
			return err
		}
		f, err := os.Open(path)
		if err != nil {
			return err
		}
		defer func() { _ = f.Close() }()
		digest, err = sum(f)
		return err
	}
	_, err := r.Output.Publish(produce, func(reader io.Reader) error {
		actual, err := sum(reader)
		if err != nil {
			return err
		}
		if !bytes.Equal(actual, digest) {
			return errMalformed
		}
		return nil
	})
	return err
}

func sum(reader io.Reader) ([]byte, error) {
	h := sha256.New()
	if _, err := io.Copy(h, reader); err != nil {
		return nil, err
	}
	return h.Sum(nil), nil
}

func (s session) album(r Request, path string) error {
	sources := make([]meter, len(r.Inputs))
	high := math.Inf(-1)
	paths := make([]string, len(r.Inputs))
	for i := range paths {
		paths[i] = fmt.Sprintf("%s/%03d.wav", s.home, i+1)
	}
	if err := s.normalize(r, r.Inputs, paths); err != nil {
		return err
	}
	for i, in := range r.Inputs {
		src, e := s.measure(in, false)
		if e != nil {
			return e
		}
		sources[i] = src
		high = max(high, src.peak)
	}
	top, bottom := math.Inf(-1), math.Inf(1)
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	z := zip.NewWriter(f)
	for i, p := range paths {
		if err = s.verifyTrack(r, p, sources[i], -3+sources[i].peak-high); err != nil {
			break
		}
		top = max(top, r.Levels.trackPeak)
		bottom = min(bottom, r.Levels.trackPeak)
		var w io.Writer
		w, err = z.Create(fmt.Sprintf("%03d.wav", i+1))
		if err != nil {
			break
		}
		if err = copyFile(w, p); err != nil {
			break
		}
	}
	r.Levels.Span = int(math.Round(top - bottom))
	zipErr := z.Close()
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if zipErr != nil {
		return zipErr
	}
	return closeErr
}

func copyFile(w io.Writer, path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	_, err = io.Copy(w, f)
	return err
}

func (s session) audioHash(path string) (string, error) {
	end, err := s.exec("ffmpeg", "-nostdin", "-v", "error", "-xerror", "-i", platform.FileArg(path), "-map", "0:a", "-c", "copy", "-abort_on", "empty_output", "-shortest", "-f", "hash", "-")
	if err != nil {
		return "", err
	}
	hash := strings.TrimSpace(string(end.Stdout))
	if !strings.HasPrefix(hash, "SHA256=") || len(hash) != 71 {
		return "", errMalformed
	}
	return hash, nil
}

func (s session) tag(r Request, path string) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	err = copyFile(f, r.Inputs[0])
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	if err = s.normalize(r, []string{path}, []string{s.home + "/unused" + filepath.Ext(path)}); err != nil {
		return err
	}
	ext := strings.ToLower(filepath.Ext(path))
	args := []string{"-nostdin", "-v", "error", "-i", path}
	if ext == ".ogg" || ext == ".opus" {
		args = append(args, "-map_metadata", "0:s:a:0")
	}
	end, err := s.exec("ffmpeg", append(args, "-shortest", "-f", "ffmetadata", "-")...)
	if err != nil {
		return err
	}
	if !r.Levels.validTags(ext, string(end.Stdout)) {
		return errMalformed
	}
	before, err := s.audioHash(r.Inputs[0])
	if err != nil {
		return err
	}
	after, err := s.audioHash(path)
	if err != nil {
		return err
	}
	if before != after {
		return errMalformed
	}
	return nil
}

// Compare the tags with pass two, including Opus signed Q7.8 gain.
// See sources/probes.txt for the upstream rounding rules.
func (l *Levels) validTags(ext, metadata string) bool {
	l.Gain256 = int(math.RoundToEven(256 * l.gain))
	want := map[string]string{
		"REPLAYGAIN_TRACK_GAIN": fmt.Sprintf("%.2f dB", l.gain),
		"REPLAYGAIN_TRACK_PEAK": fmt.Sprintf("%.6f", math.Pow(10, l.truePeak/20)),
	}
	if ext == ".opus" {
		want = map[string]string{"R128_TRACK_GAIN": strconv.Itoa(l.Gain256)}
	}
	found := map[string]bool{}
	for _, line := range strings.Split(metadata, "\n") {
		k, v, ok := strings.Cut(line, "=")
		k = strings.ToUpper(k)
		if expected, known := want[k]; known {
			if !ok || found[k] || v != expected {
				return false
			}
			found[k] = true
		}
	}
	return len(found) == len(want)
}
