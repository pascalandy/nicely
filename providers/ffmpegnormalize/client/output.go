package client

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"fmt"
	"io"
	"os"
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
				err = s.measure(path, r.Levels)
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

func (s session) decode(path string) error {
	_, err := s.exec("ffmpeg", "-nostdin", "-v", "error", "-xerror", "-err_detect", "explode", "-i", path, "-map", "0:a:0", "-abort_on", "empty_output", "-f", "null", "-")
	return err
}

func (s session) album(r Request, path string) error {
	paths := make([]string, len(r.Inputs))
	for i := range paths {
		paths[i] = fmt.Sprintf("%s/%03d.wav", s.home, i+1)
	}
	if err := s.normalize(r, r.Inputs, paths); err != nil {
		return err
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	z := zip.NewWriter(f)
	for i, p := range paths {
		if err = s.decode(p); err != nil {
			break
		}
		var w io.Writer
		w, err = z.Create(fmt.Sprintf("%03d.wav", i+1))
		if err != nil {
			break
		}
		if err = copyFile(w, p); err != nil {
			break
		}
	}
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
	end, err := s.exec("ffmpeg", "-nostdin", "-v", "error", "-xerror", "-i", platform.FileArg(path), "-map", "0:a", "-c", "copy", "-f", "hash", "-")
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
	if err = s.normalize(r, []string{path}, []string{s.home + "/unused.mp3"}); err != nil {
		return err
	}
	end, err := s.exec("ffmpeg", "-nostdin", "-v", "error", "-i", path, "-f", "ffmetadata", "-")
	if err != nil {
		return err
	}
	for _, key := range []string{"REPLAYGAIN_TRACK_GAIN=", "REPLAYGAIN_TRACK_PEAK="} {
		if !bytes.Contains(bytes.ToUpper(end.Stdout), []byte("\n"+key)) {
			return errMalformed
		}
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
