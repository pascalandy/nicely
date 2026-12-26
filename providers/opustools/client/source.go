package client

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"math"
	"os"
)

// Source describes the audio file that opusenc reads. Frames counts samples per channel, and is -1 when the header leaves it out.
type Source struct {
	Format         string
	Channels, Rate int
	Frames         int64
}

// length gives the samples at 48 kHz that opusenc makes of the source.
func (s Source) length() int64 {
	return (s.Frames*48000 + int64(s.Rate) - 1) / int64(s.Rate)
}

// inspectSource reads the header, because opusenc encodes what is left of a cut or damaged file with exit 0.
func inspectSource(path string, o EncodeOptions) (Source, error) {
	file, err := os.Open(path)
	if err != nil {
		return Source{}, err
	}
	defer func() { _ = file.Close() }()
	info, err := file.Stat()
	if err != nil {
		return Source{}, err
	}
	whole := io.NewSectionReader(file, 0, info.Size())
	s, err := readSource(whole, o)
	switch {
	case err != nil:
		return s, err
	case s.Channels < 1:
		return s, errDamaged
	case s.Rate < 100 || s.Rate > 768000 || s.Channels > 255:
		return s, errUnsupported
	case s.Frames == 0:
		return s, errEmpty
	}
	return s, nil
}

// checkForm compares the size of the whole form with the file. end is where the sound ends.
// A program that writes to a pipe leaves 0 or a very large size. Some programs count the 8 bytes before the form too.
func checkForm(r *io.SectionReader, order binary.ByteOrder, end int64) error {
	const header = 8
	form, err := chunkAt(r, 0, order)
	switch {
	case err != nil:
		return err
	case form.size == 0 || form.size >= wavStream:
		return nil
	case form.at+form.size > r.Size()+header:
		return errCut
	case form.at+form.size < end:
		return errDamaged
	}
	return nil
}

func readSource(r *io.SectionReader, o EncodeOptions) (Source, error) {
	if o.Raw {
		return o.rawSource(r.Size())
	}
	head := make([]byte, 12)
	if n, err := r.ReadAt(head, 0); n < len(head) {
		if n == 0 {
			return Source{}, errEmpty
		}
		if !errors.Is(err, io.EOF) {
			return Source{}, err
		}
		return Source{}, errUnsupported
	}
	kind := string(head[8:])
	wav := string(head[:4]) == "RIFF" && kind == "WAVE"
	if o.IgnoreLength && !wav {
		return Source{}, usage("ignore_length", "--ignore-length works only with a WAV file")
	}
	switch {
	case wav:
		return readWAV(r, o.IgnoreLength)
	case string(head[:4]) == "FORM" && (kind == "AIFF" || kind == "AIFC"):
		return readAIFF(r, kind == "AIFC")
	case string(head[:4]) == "fLaC":
		return readFLAC(r, 4, "flac")
	case string(head[:4]) == "OggS":
		p, err := readPage(bufio.NewReader(r))
		if err != nil {
			return Source{}, err
		}
		if !bytes.HasPrefix(p.body, []byte("\x7fFLAC")) || len(p.body) < 13 || string(p.body[9:13]) != "fLaC" {
			return Source{}, errUnsupported
		}
		return readFLAC(r, 27+int64(len(p.sizes))+13, "ogg-flac")
	}
	return Source{}, errUnsupported
}

// readFLAC reads the first metadata block, which is always STREAMINFO.
func readFLAC(r io.ReaderAt, at int64, format string) (Source, error) {
	block := make([]byte, 4+34)
	if n, _ := r.ReadAt(block, at); n < len(block) {
		return Source{}, errCut
	}
	if block[0]&0x7f != 0 || block[3] != 34 {
		return Source{}, errDamaged
	}
	facts := binary.BigEndian.Uint64(block[14:])
	s := Source{Format: format, Rate: int(facts >> 44), Channels: int(facts>>41&7) + 1, Frames: int64(facts & (1<<36 - 1))}
	if s.Frames == 0 {
		s.Frames = -1
	}
	return s, nil
}

// chunk is one part of a WAV or AIFF file. at is the place of its content.
type chunk struct {
	id       string
	at, size int64
}

func (c chunk) next() int64 { return c.at + c.size + c.size&1 }

func chunkAt(r *io.SectionReader, at int64, order binary.ByteOrder) (chunk, error) {
	head := make([]byte, 8)
	if n, _ := r.ReadAt(head, at); n < len(head) {
		return chunk{}, errCut
	}
	return chunk{string(head[:4]), at + 8, int64(order.Uint32(head[4:]))}, nil
}

// find skips chunks as opusenc does.
func find(r *io.SectionReader, at int64, id string, order binary.ByteOrder) (chunk, error) {
	for {
		c, err := chunkAt(r, at, order)
		if err != nil || c.id == id {
			return c, err
		}
		at = c.next()
	}
}

// wavStream is the size from which opusenc reads up to the end of the file. A program that writes to a pipe uses 0 or such a size.
const wavStream = 1<<31 - 65536

func readWAV(r *io.SectionReader, toEnd bool) (Source, error) {
	format, err := find(r, 12, "fmt ", binary.LittleEndian)
	if err != nil {
		return Source{}, err
	}
	f := make([]byte, 40)
	if n, _ := r.ReadAt(f[:min(40, max(format.size, 16))], format.at); format.size < 16 || n < int(min(40, format.size)) {
		return Source{}, errDamaged
	}
	word := func(at int) int { return int(binary.LittleEndian.Uint16(f[at:])) }
	s := Source{Format: "wav", Channels: word(2), Rate: int(binary.LittleEndian.Uint32(f[4:]))}
	kind, bits := word(0), word(14)
	if kind == 0xfffe {
		if format.size < 40 {
			return s, errDamaged
		}
		kind = word(24)
	}
	if (kind != 1 || bits != 8 && bits != 16 && bits != 24) && (kind != 3 || bits != 32) {
		return s, errUnsupported
	}
	if s.Channels == 0 {
		return s, errDamaged
	}
	data, err := find(r, format.next(), "data", binary.LittleEndian)
	if err != nil {
		return s, err
	}
	frame, rest := int64(s.Channels*bits/8), r.Size()-data.at
	size := data.size
	if toEnd || size == 0 || size >= wavStream {
		size = rest - rest%frame
		// A pad byte makes the length of the chunk even.
		if pad := rest%frame == 1 && rest&1 == 0; size < rest && !toEnd && !pad {
			return s, errCut
		}
	} else if err := errors.Join(checkForm(r, binary.LittleEndian, data.at+data.size), checkEnd(r, data, frame)); err != nil {
		return s, err
	}
	s.Frames = size / frame
	if kind == 3 && !finite(io.NewSectionReader(r, data.at, size)) {
		return s, errNotFinite
	}
	return s, nil
}

// checkEnd refuses a data chunk that is longer than the file, and other bytes after it than whole chunks.
func checkEnd(r *io.SectionReader, data chunk, frame int64) error {
	if data.at+data.size > r.Size() {
		return errCut
	}
	// opusenc reads four frames or fewer up to the end of the file, and so takes a later chunk as sound.
	if data.size%frame != 0 || data.size <= 4*frame && data.next() < r.Size() {
		return errDamaged
	}
	return checkChunks(r, data.next(), binary.LittleEndian)
}

func checkChunks(r *io.SectionReader, at int64, order binary.ByteOrder) error {
	for at < r.Size() {
		c, err := chunkAt(r, at, order)
		if err != nil || c.at+c.size > r.Size() {
			return errDamaged
		}
		for _, letter := range []byte(c.id) {
			if letter < ' ' || letter > '~' {
				return errDamaged
			}
		}
		at = c.next()
	}
	return nil
}

func finite(r io.Reader) bool {
	b := bufio.NewReaderSize(r, 1<<16)
	var sample [4]byte
	for {
		if _, err := io.ReadFull(b, sample[:]); err != nil {
			return errors.Is(err, io.EOF)
		}
		// All bits of the exponent are set for infinity and for a value that is not a number.
		if binary.LittleEndian.Uint32(sample[:])>>23&0xff == 0xff {
			return false
		}
	}
}

func readAIFF(r *io.SectionReader, compressed bool) (Source, error) {
	common, err := find(r, 12, "COMM", binary.BigEndian)
	if err != nil {
		return Source{}, err
	}
	need := 18
	if compressed {
		need = 22
	}
	c := make([]byte, 22)
	if n, _ := r.ReadAt(c[:need], common.at); common.size < int64(need) || n < need {
		return Source{}, errDamaged
	}
	word := func(at int) int { return int(binary.BigEndian.Uint16(c[at:])) }
	bits := word(6)
	// The sample rate is a float of 80 bits.
	rate := math.Ldexp(float64(binary.BigEndian.Uint64(c[10:])), word(8)&0x7fff-16383-63)
	if bits != 8 && bits != 16 || rate < 100 || rate > 768000 || compressed && string(c[18:]) != "NONE" && string(c[18:]) != "sowt" {
		return Source{}, errUnsupported
	}
	s := Source{Format: "aiff", Channels: word(0), Rate: int(rate + 0.5), Frames: int64(binary.BigEndian.Uint32(c[2:]))}
	sound, err := find(r, 12, "SSND", binary.BigEndian)
	if err != nil {
		return s, err
	}
	place := make([]byte, 8)
	if n, _ := r.ReadAt(place, sound.at); n < len(place) || sound.size < 8 {
		return s, errCut
	}
	if binary.BigEndian.Uint32(place[4:]) != 0 {
		return s, errUnsupported
	}
	frame := int64(s.Channels * bits / 8)
	end, last := sound.at+8+int64(binary.BigEndian.Uint32(place))+s.Frames*frame, sound.at+sound.size
	if end > last || last > r.Size() {
		return s, errCut
	}
	if last-end >= max(frame, 2) {
		return s, errDamaged
	}
	return s, errors.Join(checkForm(r, binary.BigEndian, last), checkChunks(r, sound.next(), binary.BigEndian))
}
