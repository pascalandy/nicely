package client

import (
	"encoding/binary"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
)

// WAVInfo holds parsed header metadata from a standard PCM WAV file.
type WAVInfo struct {
	SampleRate    int
	Channels      int
	BitsPerSample int
	TotalSamples  uint64
	DataBytes     uint64
}

// ParseWAVFile validates RIFF/WAVE framing, fmt parameters, and complete PCM data chunk length.
func ParseWAVFile(path string) (WAVInfo, error) {
	f, err := os.Open(path)
	if err != nil {
		return WAVInfo{}, err
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil {
		return WAVInfo{}, err
	}
	var head [12]byte
	if _, err := io.ReadFull(f, head[:]); err != nil {
		return WAVInfo{}, fmt.Errorf("short WAV header: %w", err)
	}
	if string(head[:4]) != "RIFF" || string(head[8:12]) != "WAVE" {
		return WAVInfo{}, fmt.Errorf("not a RIFF WAVE file")
	}
	riffSize := int64(binary.LittleEndian.Uint32(head[4:8]))
	if riffSize+8 != info.Size() {
		return WAVInfo{}, fmt.Errorf("WAV RIFF size %d does not match file size %d", riffSize+8, info.Size())
	}
	var (
		hasFmt, hasData bool
		channels, rate  int
		bps             int
		dataSize        uint64
		chunkHdr        [8]byte
		pos             int64 = 12
	)
	for pos < info.Size() {
		if _, err := io.ReadFull(f, chunkHdr[:]); err != nil {
			return WAVInfo{}, fmt.Errorf("truncated WAV chunk header: %w", err)
		}
		pos += 8
		chunkSize := int64(binary.LittleEndian.Uint32(chunkHdr[4:8]))
		if chunkSize < 0 || pos+chunkSize > info.Size() {
			return WAVInfo{}, fmt.Errorf("truncated WAV chunk %q", string(chunkHdr[:4]))
		}
		switch string(chunkHdr[:4]) {
		case "fmt ":
			if chunkSize < 16 {
				return WAVInfo{}, fmt.Errorf("short WAV fmt chunk")
			}
			fmtBuf := make([]byte, chunkSize)
			if _, err := io.ReadFull(f, fmtBuf); err != nil {
				return WAVInfo{}, err
			}
			channels = int(binary.LittleEndian.Uint16(fmtBuf[2:4]))
			rate = int(binary.LittleEndian.Uint32(fmtBuf[4:8]))
			bps = int(binary.LittleEndian.Uint16(fmtBuf[14:16]))
			if channels < 1 || rate <= 0 || bps < 8 || bps%8 != 0 {
				return WAVInfo{}, fmt.Errorf("invalid WAV audio parameters")
			}
			hasFmt = true
		case "data":
			if !hasFmt {
				return WAVInfo{}, fmt.Errorf("WAV data chunk before fmt chunk")
			}
			if _, err := f.Seek(chunkSize, io.SeekCurrent); err != nil {
				return WAVInfo{}, err
			}
			dataSize, hasData = uint64(chunkSize), true
		default:
			if _, err := f.Seek(chunkSize, io.SeekCurrent); err != nil {
				return WAVInfo{}, err
			}
		}
		pos += chunkSize
		if chunkSize&1 == 1 && pos < info.Size() {
			if _, err := f.Seek(1, io.SeekCurrent); err != nil {
				return WAVInfo{}, err
			}
			pos++
		}
	}
	if !hasFmt || !hasData || dataSize == 0 {
		return WAVInfo{}, fmt.Errorf("missing WAV fmt or non-empty data chunk")
	}
	frameBytes := uint64(channels) * uint64(bps/8)
	if dataSize%frameBytes != 0 {
		return WAVInfo{}, fmt.Errorf("WAV data size %d is not frame-aligned", dataSize)
	}
	return WAVInfo{
		SampleRate: rate, Channels: channels, BitsPerSample: bps,
		TotalSamples: dataSize / frameBytes, DataBytes: dataSize,
	}, nil
}

// ValidateEncodeInput checks WAV/AIFF/MP3 container completeness before encoding so LAME cannot silently truncate.
func ValidateEncodeInput(path string) (*WAVInfo, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	info, statErr := f.Stat()
	var head [12]byte
	n, _ := io.ReadFull(f, head[:])
	_ = f.Close()
	if statErr != nil {
		return nil, statErr
	}
	if n < 4 {
		return nil, &InvalidMediaError{Path: path}
	}
	switch {
	case string(head[:4]) == "RIFF":
		wav, err := ParseWAVFile(path)
		if err != nil {
			return nil, &InvalidMediaError{Path: path}
		}
		return &wav, nil
	case string(head[:4]) == "FORM":
		if n < 8 || int64(binary.BigEndian.Uint32(head[4:8]))+8 != info.Size() {
			return nil, &InvalidMediaError{Path: path}
		}
		return nil, nil
	case string(head[:3]) == "ID3" || (head[0] == 0xff && head[1]&0xe0 == 0xe0):
		if _, err := ParseMP3File(path); err != nil {
			return nil, &InvalidMediaError{Path: path}
		}
		return nil, nil
	default:
		return nil, nil
	}
}

// VerifyDecodedWAV verifies decoded WAV framing, parameters, and sample count against input MP3 metadata.
func VerifyDecodedWAV(stagePath string, inMP3 MP3Info) error {
	wav, err := ParseWAVFile(stagePath)
	if err != nil {
		return err
	}
	if wav.SampleRate != inMP3.SampleRate || wav.Channels != inMP3.Channels {
		return fmt.Errorf("decoded WAV format does not match input MP3")
	}
	if inMP3.HasLameGapless {
		if wav.TotalSamples != inMP3.ExactDecodedSamples {
			return fmt.Errorf("decoded WAV samples %d do not match LAME gapless count %d", wav.TotalSamples, inMP3.ExactDecodedSamples)
		}
		return nil
	}
	total := uint64(inMP3.AudioFrames) * uint64(inMP3.SamplesPerFrame)
	minSamples := uint64(1)
	if total > 1152 {
		minSamples = total - 1152
	}
	if wav.TotalSamples < minSamples || wav.TotalSamples > total {
		return fmt.Errorf("decoded WAV samples %d outside expected MP3 range [%d,%d]", wav.TotalSamples, minSamples, total)
	}
	return nil
}

// ParseGenreList validates LAME --genre-list stderr output against ID3v1 invariants.
func ParseGenreList(stderr []byte) ([]Genre, error) {
	trimmed := strings.TrimSpace(string(stderr))
	if trimmed == "" {
		return nil, fmt.Errorf("empty genre list")
	}
	lines := strings.Split(trimmed, "\n")
	out := make([]Genre, 0, len(lines))
	seen := make(map[int]bool, len(lines))
	for _, line := range lines {
		fields := strings.Fields(line)
		if len(fields) < 2 {
			return nil, fmt.Errorf("malformed genre row: %q", line)
		}
		id, err := strconv.Atoi(fields[0])
		if err != nil || id < 0 || id > 255 {
			return nil, fmt.Errorf("invalid genre id: %q", fields[0])
		}
		if seen[id] {
			return nil, fmt.Errorf("duplicate genre id: %d", id)
		}
		name := strings.Join(fields[1:], " ")
		if name == "" {
			return nil, fmt.Errorf("empty genre name for id %d", id)
		}
		seen[id] = true
		out = append(out, Genre{ID: id, Name: name})
	}
	if len(out) < 80 {
		return nil, fmt.Errorf("incomplete genre list: %d entries", len(out))
	}
	for id := range len(out) {
		if !seen[id] {
			return nil, fmt.Errorf("missing contiguous genre id %d", id)
		}
	}
	return out, nil
}
