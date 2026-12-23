package client

import (
	"bytes"
	"crypto/md5" //nolint:gosec // Matches RFC 9639 FLAC STREAMINFO PCM MD5 checksum.
	"encoding/binary"
	"fmt"
	"io"
	"os"
)

var (
	flacMagic = []byte("fLaC")
	riffMagic = []byte("RIFF")
	waveMagic = []byte("WAVE")
	zeroMD5   [16]byte
)

// StreamInfo holds parsed metadata from a FLAC STREAMINFO block (RFC 9639).
type StreamInfo struct {
	SampleRate       int
	Channels         int
	BitsPerSample    int
	TotalSamples     uint64
	ExpectedPCMBytes uint64
	MD5              [16]byte
}

// WAVInfo holds parsed header and PCM checksum metadata from a standard PCM WAV file.
type WAVInfo struct {
	SampleRate    int
	Channels      int
	BitsPerSample int
	TotalSamples  uint64
	DataBytes     uint64
	SignedPCMMD5  [16]byte
}

// ParseStreamInfo parses the leading STREAMINFO metadata block of a FLAC file.
func ParseStreamInfo(path string) (StreamInfo, error) {
	f, err := os.Open(path)
	if err != nil {
		return StreamInfo{}, err
	}
	defer func() { _ = f.Close() }()
	var hdr [42]byte
	if _, err := io.ReadFull(f, hdr[:]); err != nil {
		return StreamInfo{}, fmt.Errorf("short FLAC header: %w", err)
	}
	if !bytes.Equal(hdr[:4], flacMagic) {
		return StreamInfo{}, fmt.Errorf("missing fLaC magic")
	}
	blockType := hdr[4] & 0x7f
	blockLen := int(hdr[5])<<16 | int(hdr[6])<<8 | int(hdr[7])
	if blockType != 0 || blockLen != 34 {
		return StreamInfo{}, fmt.Errorf("expected 34-byte STREAMINFO block, got type %d len %d", blockType, blockLen)
	}
	si := hdr[8:42]
	sampleRate := int(si[10])<<12 | int(si[11])<<4 | int(si[12]>>4)
	channels := int((si[12]>>1)&0x07) + 1
	bps := int(((si[12]&0x01)<<4)|(si[13]>>4)) + 1
	samples := (uint64(si[13]&0x0f) << 32) | uint64(binary.BigEndian.Uint32(si[14:18]))
	if sampleRate <= 0 || channels < 1 || bps < 4 {
		return StreamInfo{}, fmt.Errorf("invalid STREAMINFO audio parameters")
	}
	bytesPerSample := uint64((bps + 7) / 8)
	var sum [16]byte
	copy(sum[:], si[18:34])
	return StreamInfo{
		SampleRate:       sampleRate,
		Channels:         channels,
		BitsPerSample:    bps,
		TotalSamples:     samples,
		ExpectedPCMBytes: samples * uint64(channels) * bytesPerSample,
		MD5:              sum,
	}, nil
}

// VerifyEncodedFLAC validates FLAC magic, STREAMINFO, metadata framing, and a leading audio frame sync.
func VerifyEncodedFLAC(path string) (StreamInfo, error) {
	si, err := ParseStreamInfo(path)
	if err != nil {
		return StreamInfo{}, err
	}
	if si.TotalSamples == 0 || si.MD5 == zeroMD5 {
		return StreamInfo{}, fmt.Errorf("encoded FLAC missing STREAMINFO sample count or MD5")
	}
	f, err := os.Open(path)
	if err != nil {
		return StreamInfo{}, err
	}
	defer func() { _ = f.Close() }()
	if _, err := f.Seek(4, io.SeekStart); err != nil {
		return StreamInfo{}, err
	}
	var blk [4]byte
	for {
		if _, err := io.ReadFull(f, blk[:]); err != nil {
			return StreamInfo{}, fmt.Errorf("truncated FLAC metadata block: %w", err)
		}
		last := blk[0]&0x80 != 0
		blkLen := int64(blk[1])<<16 | int64(blk[2])<<8 | int64(blk[3])
		if _, err := f.Seek(blkLen, io.SeekCurrent); err != nil {
			return StreamInfo{}, fmt.Errorf("truncated FLAC metadata payload: %w", err)
		}
		if last {
			break
		}
	}
	var sync [2]byte
	if _, err := io.ReadFull(f, sync[:]); err != nil {
		return StreamInfo{}, fmt.Errorf("missing FLAC audio frame: %w", err)
	}
	if sync[0] != 0xff || (sync[1]&0xfe) != 0xf8 {
		return StreamInfo{}, fmt.Errorf("invalid FLAC frame sync: %02x %02x", sync[0], sync[1])
	}
	return si, nil
}

func hashSignedPCM(r io.Reader, size int64, bps int) ([16]byte, error) {
	h := md5.New() //nolint:gosec // Matches RFC 9639 FLAC STREAMINFO PCM MD5.
	var out [16]byte
	if bps == 8 {
		buf := make([]byte, 4096)
		rem := size
		for rem > 0 {
			step := min(int64(len(buf)), rem)
			n, err := io.ReadFull(r, buf[:step])
			if err != nil {
				return out, fmt.Errorf("truncated WAV data chunk: %w", err)
			}
			for i := range n {
				buf[i] ^= 0x80
			}
			_, _ = h.Write(buf[:n])
			rem -= int64(n)
		}
		copy(out[:], h.Sum(nil))
		return out, nil
	}
	n, err := io.CopyN(h, r, size)
	if err != nil || n != size {
		return out, fmt.Errorf("truncated WAV data chunk")
	}
	copy(out[:], h.Sum(nil))
	return out, nil
}

// ParseWAVInfo parses a standard PCM WAV file and computes its RFC 9639 signed PCM MD5.
func ParseWAVInfo(path string) (WAVInfo, error) {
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
	if !bytes.Equal(head[:4], riffMagic) || !bytes.Equal(head[8:12], waveMagic) {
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
		pcmMD5          [16]byte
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
			return WAVInfo{}, fmt.Errorf("WAV chunk exceeds file size")
		}
		tag := string(chunkHdr[:4])
		switch tag {
		case "fmt ":
			if chunkSize < 16 {
				return WAVInfo{}, fmt.Errorf("short WAV fmt chunk")
			}
			fmtBuf := make([]byte, chunkSize)
			if _, err := io.ReadFull(f, fmtBuf); err != nil {
				return WAVInfo{}, fmt.Errorf("truncated WAV fmt chunk: %w", err)
			}
			audioFmt := binary.LittleEndian.Uint16(fmtBuf[0:2])
			if audioFmt != 1 && audioFmt != 0xfffe {
				return WAVInfo{}, fmt.Errorf("unsupported WAV format %d", audioFmt)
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
			sum, hashErr := hashSignedPCM(f, chunkSize, bps)
			if hashErr != nil {
				return WAVInfo{}, hashErr
			}
			dataSize, pcmMD5, hasData = uint64(chunkSize), sum, true
		default:
			if _, err := f.Seek(chunkSize, io.SeekCurrent); err != nil {
				return WAVInfo{}, fmt.Errorf("truncated WAV chunk: %w", err)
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
		return WAVInfo{}, fmt.Errorf("WAV data size %d is not aligned to frame size %d", dataSize, frameBytes)
	}
	return WAVInfo{
		SampleRate:    rate,
		Channels:      channels,
		BitsPerSample: bps,
		TotalSamples:  dataSize / frameBytes,
		DataBytes:     dataSize,
		SignedPCMMD5:  pcmMD5,
	}, nil
}

// VerifyDecodedWAV validates WAV framing, audio format, exact PCM length, and RFC 9639 PCM MD5.
func VerifyDecodedWAV(path string, si StreamInfo) error {
	if si.TotalSamples == 0 || si.MD5 == zeroMD5 {
		return fmt.Errorf("cannot verify decoded WAV without resolved STREAMINFO sample count and MD5")
	}
	wav, err := ParseWAVInfo(path)
	if err != nil {
		return err
	}
	if wav.Channels != si.Channels || wav.SampleRate != si.SampleRate || wav.BitsPerSample != ((si.BitsPerSample+7)/8)*8 {
		return fmt.Errorf("decoded WAV format does not match FLAC STREAMINFO")
	}
	if wav.DataBytes != si.ExpectedPCMBytes {
		return fmt.Errorf("WAV data length %d does not match STREAMINFO %d", wav.DataBytes, si.ExpectedPCMBytes)
	}
	if wav.SignedPCMMD5 != si.MD5 {
		return fmt.Errorf("decoded WAV PCM MD5 does not match STREAMINFO")
	}
	return nil
}
