package client

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"hash"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// maxFile bounds the files that the provider reads into memory to check them.
const maxFile = 2_000_000_000

// media is what the provider reads of one audio file, without rsgain.
type media struct {
	// sound is a digest of the audio data, which a change of tags never touches.
	sound [sha256.Size]byte
	// tags holds the loudness tags of the file, by name in uppercase.
	tags map[string][]string
	// apeGain reports ReplayGain values in an APE tag of an MP3 file, which rsgain neither reads nor removes.
	apeGain bool
	// headerGain is the output gain in the header of an Opus file, in 1/256 dB.
	headerGain int16
}

// readers holds the formats whose audio data the provider can check, by file extension.
var readers = map[string]func([]byte) (media, error){
	".flac": readFLAC,
	".mp3":  func(b []byte) (media, error) { return readMPEG(b, 1) },
	".mp2":  func(b []byte) (media, error) { return readMPEG(b, 2) },
	".ogg":  func(b []byte) (media, error) { return readOgg(b, "\x01vorbis", "\x03vorbis") },
	".oga":  func(b []byte) (media, error) { return readOgg(b, "\x01vorbis", "\x03vorbis") },
	".opus": func(b []byte) (media, error) { return readOgg(b, "OpusHead", "OpusTags") },
	".m4a":  readMP4,
	".mp4":  readMP4,
	".wav":  func(b []byte) (media, error) { return readChunks(b, wav) },
	".aiff": func(b []byte) (media, error) { return readChunks(b, aiff) },
	".aif":  func(b []byte) (media, error) { return readChunks(b, aiff) },
}

// extension returns the lowercase extension of a path, which selects the format as in rsgain.
func extension(path string) string { return strings.ToLower(filepath.Ext(path)) }

// inspect reads the whole file and checks its structure, because rsgain exits 0 on a cut file.
func inspect(path string) (media, error) {
	if readers[extension(path)] == nil {
		return media{}, errUnsupported
	}
	info, err := os.Stat(path)
	if err != nil {
		return media{}, err
	}
	if info.Size() > maxFile {
		return media{}, errUnsupported
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return media{}, err
	}
	return parse(path, b)
}

// parse reads the content of a file, whose path gives the format.
func parse(path string, b []byte) (media, error) {
	m, err := readers[extension(path)](b)
	if extension(path) != ".opus" {
		// rsgain changes these tags in Opus files only.
		maps.DeleteFunc(m.tags, func(name string, _ []string) bool { return strings.HasPrefix(name, "R128_") })
	}
	return m, err
}

// digest hashes parts with their lengths, so that no byte moves from one part to the next.
type digest struct{ hash.Hash }

func newDigest() digest { return digest{sha256.New()} }

func (d digest) part(b []byte) {
	var n [8]byte
	binary.BigEndian.PutUint64(n[:], uint64(len(b)))
	_, _ = d.Write(n[:])
	_, _ = d.Write(b)
}

func (d digest) sum() (s [sha256.Size]byte) {
	d.Sum(s[:0])
	return s
}

// cut returns n bytes at off, or false when the data ends before.
func cut(b []byte, off, n int) ([]byte, bool) {
	if off < 0 || n < 0 || off > len(b) || n > len(b)-off {
		return nil, false
	}
	return b[off : off+n], true
}

// tagNames holds the tags that rsgain replaces and removes.
var tagNames = []string{
	"REPLAYGAIN_TRACK_GAIN", "REPLAYGAIN_TRACK_PEAK", "REPLAYGAIN_TRACK_RANGE",
	"REPLAYGAIN_ALBUM_GAIN", "REPLAYGAIN_ALBUM_PEAK", "REPLAYGAIN_ALBUM_RANGE",
	"REPLAYGAIN_REFERENCE_LOUDNESS", "R128_TRACK_GAIN", "R128_ALBUM_GAIN",
}

// keep adds a tag when it is one of tagNames.
func keep(tags map[string][]string, name, value string) {
	name = strings.ToUpper(name)
	if slices.Contains(tagNames, name) {
		tags[name] = append(tags[name], value)
	}
}

// blank reports that only padding is left.
func blank(b []byte) bool { return len(bytes.TrimLeft(b, "\x00")) == 0 }

// readComments reads a Vorbis comment, which FLAC, Ogg Vorbis, and Opus share. It returns the bytes after the comments.
func readComments(b []byte, tags map[string][]string) ([]byte, error) {
	next := func() ([]byte, bool) {
		n, ok := cut(b, 0, 4)
		if !ok {
			return nil, false
		}
		text, ok := cut(b, 4, int(binary.LittleEndian.Uint32(n)))
		if ok {
			b = b[4+len(text):]
		}
		return text, ok
	}
	if _, ok := next(); !ok {
		return nil, errDamaged
	}
	n, ok := cut(b, 0, 4)
	if !ok {
		return nil, errDamaged
	}
	b = b[4:]
	for range binary.LittleEndian.Uint32(n) {
		text, ok := next()
		if !ok {
			return nil, errDamaged
		}
		name, value, _ := strings.Cut(string(text), "=")
		keep(tags, name, value)
	}
	return b, nil
}
