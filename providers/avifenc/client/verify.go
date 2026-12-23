package client

import (
	"bufio"
	"encoding/binary"
	"errors"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"math"
	"os"
	"strconv"
	"strings"
)

var (
	errIncomplete = errors.New("incomplete AVIF output")
	errNotAVIF    = errors.New("invalid AVIF output")
)

const (
	maxFtyp     = 4096
	minMetaBody = 12
	minMoovBody = 8
)

// VerifyAVIF validates top-level ISO BMFF structure on the staged output.
// It requires an initial avif or avis ftyp box, a non-empty container box,
// a non-empty mdat box, and exact box termination at EOF.
func VerifyAVIF(r io.Reader) error {
	var seenFtyp, avifBrand, container, hasMdat bool
	for first := true; ; first = false {
		kind, payload, err := readHeader(r)
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return err
		}
		if first && kind != "ftyp" {
			return errNotAVIF
		}
		switch kind {
		case "ftyp":
			if payload < 8 || payload > maxFtyp {
				return errNotAVIF
			}
			body := make([]byte, payload)
			if _, err := io.ReadFull(r, body); err != nil {
				return errIncomplete
			}
			seenFtyp, avifBrand = true, isAVIFBrand(body)
			continue
		case "meta":
			if payload < minMetaBody {
				return errNotAVIF
			}
			container = true
		case "moov":
			if payload < minMoovBody {
				return errNotAVIF
			}
			container = true
		case "mdat":
			if payload > 0 {
				hasMdat = true
			}
		}
		if _, err := io.CopyN(io.Discard, r, payload); err != nil {
			return errIncomplete
		}
	}
	if !seenFtyp || !avifBrand || !container || !hasMdat {
		return errNotAVIF
	}
	return nil
}

func readHeader(r io.Reader) (string, int64, error) {
	var head [8]byte
	if _, err := io.ReadFull(r, head[:]); err != nil {
		if errors.Is(err, io.EOF) {
			return "", 0, io.EOF
		}
		return "", 0, errIncomplete
	}
	size := uint64(binary.BigEndian.Uint32(head[:4]))
	kind := string(head[4:8])
	header := uint64(8)
	if size == 1 {
		var large [8]byte
		if _, err := io.ReadFull(r, large[:]); err != nil {
			return "", 0, errIncomplete
		}
		size = binary.BigEndian.Uint64(large[:])
		header = 16
	}
	if size < header || size > math.MaxInt64 {
		return "", 0, errNotAVIF
	}
	return kind, int64(size - header), nil
}

func isAVIFBrand(ftyp []byte) bool {
	for i := 0; i+4 <= len(ftyp); i += 4 {
		if i == 4 {
			continue
		}
		switch string(ftyp[i : i+4]) {
		case "avif", "avis":
			return true
		}
	}
	return false
}

func verifyFileAVIF(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	return VerifyAVIF(f)
}

func readInputDimensions(path string) (int, int, bool) {
	f, err := os.Open(path)
	if err != nil {
		return 0, 0, false
	}
	defer func() { _ = f.Close() }()
	if cfg, _, err := image.DecodeConfig(f); err == nil && cfg.Width > 0 && cfg.Height > 0 {
		return cfg.Width, cfg.Height, true
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return 0, 0, false
	}
	line, err := bufio.NewReaderSize(f, 256).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return 0, 0, false
	}
	return parseY4MDimensions(line)
}

func parseY4MDimensions(header string) (int, int, bool) {
	fields := strings.Fields(header)
	if len(fields) < 3 || fields[0] != "YUV4MPEG2" {
		return 0, 0, false
	}
	var w, h int
	for _, field := range fields[1:] {
		if strings.HasPrefix(field, "W") {
			if n, err := strconv.Atoi(field[1:]); err == nil && n > 0 {
				w = n
			}
		}
		if strings.HasPrefix(field, "H") {
			if n, err := strconv.Atoi(field[1:]); err == nil && n > 0 {
				h = n
			}
		}
	}
	return w, h, w > 0 && h > 0
}
