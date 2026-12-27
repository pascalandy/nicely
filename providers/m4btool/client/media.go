package client

import (
	"bytes"
	"encoding/binary"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/wrap"
)

// A decoder can stop cleanly before an incomplete trailing box or MP3 frame.
func complete(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return false
	}
	size := info.Size()
	var head [16]byte
	if _, err = f.ReadAt(head[:], 0); err != nil {
		return false
	}
	if string(head[4:8]) != "ftyp" {
		return trackSize(f, head, size)
	}
	var audio, index bool
	for pos := int64(0); pos < size; {
		if _, err = f.ReadAt(head[:8], pos); err != nil {
			return false
		}
		n := int64(binary.BigEndian.Uint32(head[:4]))
		switch string(head[4:8]) {
		case "mdat":
			audio = true
		case "moov":
			index = true
		}
		if n == 0 {
			n = size - pos
		}
		if n == 1 {
			if _, err = f.ReadAt(head[8:], pos+8); err != nil {
				return false
			}
			n = int64(binary.BigEndian.Uint64(head[8:]))
			if n < 16 {
				return false
			}
		}
		if n < 8 || n > size-pos {
			return false
		}
		pos += n
	}
	return audio && index
}

func trackSize(f *os.File, head [16]byte, size int64) bool {
	var start int64
	if string(head[:3]) == "ID3" {
		for _, b := range head[6:10] {
			start = start*128 + int64(b)
		}
		start += 10
		if head[5]&16 != 0 {
			start += 10
		}
	}
	var frame [64]byte
	if _, err := f.ReadAt(frame[:], start); err != nil {
		return false
	}
	if frame[0] != 255 || frame[1]&0xe0 != 0xe0 {
		return true
	}
	for _, offset := range []int{13, 21, 36} {
		b := frame[offset:]
		if string(b[:4]) != "Info" && string(b[:4]) != "Xing" {
			continue
		}
		flags := binary.BigEndian.Uint32(b[4:])
		if flags&2 != 0 {
			i := 8 + 4*int(flags&1)
			return int64(binary.BigEndian.Uint32(b[i:])) <= size-start
		}
	}
	return true
}

func (r request) decode(path string, input bool) (float64, *contract.Outcome) {
	bad := r.failed
	if input {
		bad = r.invalid
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return 0, bad()
	}
	p := r.program("ffmpeg")
	p.Args = []string{"-nostdin", "-v", "error", "-xerror", "-protocol_whitelist", "file,pipe", "-i", abs, "-map", "0:a:0", "-progress", "pipe:1", "-nostats", "-f", "null", "-"}
	e, problem := wrap.Exec(r.ctx, r.call, p)
	if problem != nil {
		return 0, problem
	}
	if e.Exit != 0 || len(e.Stderr) > 0 || !complete(path) {
		return 0, bad()
	}
	var us int64
	for line := range strings.SplitSeq(string(e.Stdout), "\n") {
		if value, ok := strings.CutPrefix(line, "out_time_us="); ok {
			us, _ = strconv.ParseInt(value, 10, 64)
		}
	}
	if us <= 0 {
		return 0, bad()
	}
	return float64(us) / 1e6, nil
}

func validCover(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer func() { _ = f.Close() }()
	cfg, kind, err := image.DecodeConfig(f)
	if err != nil || (kind != "jpeg" && kind != "png") || int64(cfg.Width)*int64(cfg.Height) > 40000000 {
		return false
	}
	if _, err = f.Seek(0, io.SeekStart); err != nil {
		return false
	}
	_, _, err = image.Decode(f)
	return err == nil
}

var mark = regexp.MustCompile(`^([0-9]{2,6}):([0-5][0-9]):([0-5][0-9])\.([0-9]{3}) (.+)$`)

func marks(path string, duration float64) []string {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var lines []string
	last := -1
	for _, line := range strings.Split(string(bytes.TrimSpace(data)), "\n") {
		line = strings.TrimSuffix(line, "\r")
		if strings.HasPrefix(line, "## total-duration:: ") {
			continue
		}
		m := mark.FindStringSubmatch(line)
		if m == nil || strings.TrimSpace(m[5]) == "" {
			return nil
		}
		n := milliseconds(m)
		if n <= last || float64(n) >= duration*1000 {
			return nil
		}
		last = n
		lines = append(lines, line)
	}
	return lines
}

func milliseconds(m []string) int {
	n := 0
	for i, base := range []int{1, 60, 60, 1000} {
		v, _ := strconv.Atoi(m[i+1])
		n = n*base + v
	}
	return n
}
