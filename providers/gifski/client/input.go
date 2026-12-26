package client

import (
	"bufio"
	"encoding/binary"
	"errors"
	"io"
	"os"
	"strconv"
	"strings"

	"github.com/pascalandy/nicely/sdk/contract"
)

const pngSignature = "\x89PNG\r\n\x1a\n"

// maxSide keeps the size of a frame within an int64.
const maxSide = 1 << 20

var errDamaged = errors.New("the file is damaged")

// starts reports whether a file starts with a text. gifski too chooses its reader by content, and not by name.
func starts(path, text string) bool {
	file, err := os.Open(path)
	if err != nil {
		return false
	}
	defer func() { _ = file.Close() }()
	head := make([]byte, len(text))
	_, err = io.ReadFull(file, head)
	return err == nil && string(head) == text
}

func isY4M(path string) bool { return starts(path, "YUV4MPEG2") }

func isGIF(path string) bool { return starts(path, "GIF8") }

// scanPNG walks the chunks of a PNG. gifski then decodes the pixels and checks each checksum.
func scanPNG(path string) (width, height int, code contract.Code) {
	file, err := os.Open(path)
	if err != nil {
		return 0, 0, CodeImageInvalid
	}
	defer func() { _ = file.Close() }()
	in := bufio.NewReader(file)
	head := make([]byte, 8+8+13+4)
	if _, err := io.ReadFull(in, head); err != nil || string(head[:8]) != pngSignature || string(head[12:16]) != "IHDR" {
		return 0, 0, CodeImageInvalid
	}
	width, height = int(binary.BigEndian.Uint32(head[16:])), int(binary.BigEndian.Uint32(head[20:]))
	for data := false; ; {
		if _, err := io.ReadFull(in, head[:8]); err != nil {
			return 0, 0, CodeImageInvalid
		}
		switch name := string(head[4:8]); {
		case name == "acTL":
			return 0, 0, CodeImageAnimated
		case name == "IDAT":
			data = true
		case name == "IEND" && data:
			if _, err := io.ReadFull(in, head[:4]); err != nil {
				return 0, 0, CodeImageInvalid
			}
			return width, height, ""
		}
		if err := skip(in, int64(binary.BigEndian.Uint32(head))+4); err != nil {
			return 0, 0, CodeImageInvalid
		}
	}
}

func skip(in io.Reader, n int64) error {
	_, err := io.CopyN(io.Discard, in, n)
	return err
}

// checkImages refuses what gifski would drop in silence, and names the image that differs in size.
func (r Request) checkImages() (width, height int, err error) {
	for i, path := range r.Inputs {
		w, h, code := scanPNG(path)
		if code != "" {
			return 0, 0, &InputError{Code: code, Path: path}
		}
		if i == 0 {
			width, height = w, h
		} else if w != width || h != height {
			return 0, 0, &InputError{Code: CodeSizeMismatch, Path: path}
		}
	}
	return width, height, nil
}

// checkY4M reads each frame header of a Y4M video, because gifski drops a cut end in silence.
func (r Request) checkY4M() (width, height int, err error) {
	path := r.Inputs[0]
	file, err := os.Open(path)
	if err != nil {
		return 0, 0, err
	}
	defer func() { _ = file.Close() }()
	if width, height, err = scanY4M(bufio.NewReaderSize(file, 1<<16)); err != nil {
		return 0, 0, &InputError{Code: CodeVideoInvalid, Path: path}
	}
	return width, height, nil
}

// checkGIF refuses a wrong version, and a frame outside the screen, which makes gifski crash.
// gifski reports the other damage itself.
func (r Request) checkGIF() (width, height int, err error) {
	path := r.Inputs[0]
	file, err := os.Open(path)
	if err != nil {
		return 0, 0, err
	}
	defer func() { _ = file.Close() }()
	in := bufio.NewReader(file)
	head := make([]byte, 13)
	_, err = io.ReadFull(in, head)
	if version := string(head[:6]); err != nil || version != "GIF87a" && version != "GIF89a" {
		return 0, 0, &InputError{Code: CodeVideoInvalid, Path: path}
	}
	at := func(i int) int { return int(binary.LittleEndian.Uint16(head[i:])) }
	width, height = at(6), at(8)
	for err = skipColors(in, head[10]); err == nil; {
		var kind byte
		switch kind, err = in.ReadByte(); {
		case err != nil:
		case kind == 0x21:
			_, err = in.Discard(1)
		case kind == 0x2c:
			if _, err = io.ReadFull(in, head[:9]); err != nil {
				break
			}
			if at(0)+at(4) > width || at(2)+at(6) > height {
				return 0, 0, &InputError{Code: CodeVideoInvalid, Path: path}
			}
			if err = skipColors(in, head[8]); err == nil {
				_, err = in.Discard(1)
			}
		default:
			err = errDamaged
		}
		if err == nil {
			_, err = io.Copy(io.Discard, &blocks{in: in})
		}
	}
	return width, height, nil
}

// skipColors passes the color table that the flags of a GIF header announce.
func skipColors(in *bufio.Reader, flags byte) error {
	if flags&0x80 == 0 {
		return nil
	}
	return skip(in, 3*(2<<(flags&7)))
}

func scanY4M(in *bufio.Reader) (width, height int, err error) {
	width, height, size, err := frameSize(in)
	if err != nil {
		return 0, 0, err
	}
	for frames := 0; ; frames++ {
		line, err := in.ReadSlice('\n')
		if err == io.EOF && len(line) == 0 && frames > 0 {
			return width, height, nil
		}
		if err != nil || string(line) != "FRAME\n" && !strings.HasPrefix(string(line), "FRAME ") {
			return 0, 0, errDamaged
		}
		if err := skip(in, size); err != nil {
			return 0, 0, err
		}
	}
}

// frameSize reads the header of a Y4M video. The formats are those of
// sources/gifski-video.txt, section Y4M color formats. gifski crashes on Cmono.
func frameSize(in *bufio.Reader) (width, height int, size int64, err error) {
	line, err := in.ReadSlice('\n')
	words := strings.Fields(string(line))
	if err != nil || len(words) == 0 || words[0] != "YUV4MPEG2" {
		return 0, 0, 0, errDamaged
	}
	var w, h int64
	format := "420"
	for _, word := range words[1:] {
		switch word[0] {
		case 'W':
			w, err = strconv.ParseInt(word[1:], 10, 32)
		case 'H':
			h, err = strconv.ParseInt(word[1:], 10, 32)
		case 'C':
			format = word[1:]
		}
		if err != nil {
			return 0, 0, 0, err
		}
	}
	if w < 1 || h < 1 || w > maxSide || h > maxSide {
		return 0, 0, 0, errDamaged
	}
	switch format {
	case "420", "420jpeg", "420mpeg2", "420paldv":
		return int(w), int(h), w*h + 2*((w+1)/2)*((h+1)/2), nil
	case "422":
		return int(w), int(h), w*h + 2*((w+1)/2)*h, nil
	case "444":
		return int(w), int(h), 3 * w * h, nil
	}
	return 0, 0, 0, errDamaged
}
