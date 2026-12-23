package client

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"os"
)

// MP3Info holds verified MPEG Layer III frame and optional Xing/LAME metadata.
type MP3Info struct {
	SampleRate          int
	Channels            int
	SamplesPerFrame     int
	AudioFrames         int
	HasXing             bool
	HasLameGapless      bool
	ExactDecodedSamples uint64
}

var (
	mp3BitratesV1 = [16]int{0, 32, 40, 48, 56, 64, 80, 96, 112, 128, 160, 192, 224, 256, 320, 0}
	mp3BitratesV2 = [16]int{0, 8, 16, 24, 32, 40, 48, 56, 64, 80, 96, 112, 128, 144, 160, 0}
	mp3Rates      = map[byte][3]int{
		3: {44100, 48000, 32000},
		2: {22050, 24000, 16000},
		0: {11025, 12000, 8000},
	}
)

// ParseMP3File walks every MPEG Layer III frame and validates Xing/Info and LAME headers.
func ParseMP3File(path string) (MP3Info, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return MP3Info{}, err
	}
	off := 0
	if len(data) >= 10 && string(data[:3]) == "ID3" {
		if data[6]&0x80 != 0 || data[7]&0x80 != 0 || data[8]&0x80 != 0 || data[9]&0x80 != 0 {
			return MP3Info{}, fmt.Errorf("invalid ID3v2 synchsafe size")
		}
		id3Size := int(data[6])<<21 | int(data[7])<<14 | int(data[8])<<7 | int(data[9])
		off = 10 + id3Size
		if off > len(data) {
			return MP3Info{}, fmt.Errorf("truncated ID3v2 tag")
		}
	}
	end := len(data)
	if end-off >= 128 && string(data[end-128:end-125]) == "TAG" {
		end -= 128
	}
	payloadStart := off
	var (
		totalFrames int
		firstSR     int
		firstCh     int
		firstSPF    int
		hasXing     bool
		xingFrames  int
		hasXingFrm  bool
		xingBytes   int
		hasXingByt  bool
		hasGapless  bool
		delay, pad  int
	)
	for off < end {
		if off+4 > end {
			return MP3Info{}, fmt.Errorf("truncated MP3 frame header at %d", off)
		}
		b0, b1, b2, b3 := data[off], data[off+1], data[off+2], data[off+3]
		if b0 != 0xff || b1&0xe0 != 0xe0 {
			return MP3Info{}, fmt.Errorf("lost MP3 frame sync at %d", off)
		}
		ver := (b1 >> 3) & 3
		layer := (b1 >> 1) & 3
		brIdx := (b2 >> 4) & 0xf
		srIdx := (b2 >> 2) & 3
		padding := int((b2 >> 1) & 1)
		mode := (b3 >> 6) & 3
		rates, okVer := mp3Rates[ver]
		if !okVer || layer != 1 || brIdx == 0 || brIdx == 15 || srIdx == 3 {
			return MP3Info{}, fmt.Errorf("invalid MP3 frame header at %d", off)
		}
		sr := rates[srIdx]
		br := mp3BitratesV2[brIdx] * 1000
		spf, coef := 576, 72
		if ver == 3 {
			br = mp3BitratesV1[brIdx] * 1000
			spf, coef = 1152, 144
		}
		frameSize := (coef*br)/sr + padding
		if frameSize < 4 || off+frameSize > end {
			return MP3Info{}, fmt.Errorf("truncated MP3 frame at %d", off)
		}
		ch := 2
		if mode == 3 {
			ch = 1
		}
		if totalFrames == 0 {
			firstSR, firstCh, firstSPF = sr, ch, spf
			sideInfo := 17
			if ver == 3 {
				if ch == 1 {
					sideInfo = 17
				} else {
					sideInfo = 32
				}
			} else if ch == 1 {
				sideInfo = 9
			}
			xp := off + 4 + sideInfo
			if xp+8 <= off+frameSize && (string(data[xp:xp+4]) == "Xing" || string(data[xp:xp+4]) == "Info") {
				hasXing = true
				flags := binary.BigEndian.Uint32(data[xp+4 : xp+8])
				p := xp + 8
				if flags&1 != 0 && p+4 <= off+frameSize {
					xingFrames = int(binary.BigEndian.Uint32(data[p : p+4]))
					hasXingFrm = true
					p += 4
				}
				if flags&2 != 0 && p+4 <= off+frameSize {
					xingBytes = int(binary.BigEndian.Uint32(data[p : p+4]))
					hasXingByt = true
				}
				frame := data[off : off+frameSize]
				if idx := bytes.Index(frame, []byte("LAME")); idx >= 0 && idx+24 <= len(frame) {
					d0, d1, d2 := int(frame[idx+21]), int(frame[idx+22]), int(frame[idx+23])
					delay = (d0 << 4) | (d1 >> 4)
					pad = ((d1 & 0x0f) << 8) | d2
					hasGapless = true
				}
			}
		} else if sr != firstSR || ch != firstCh || spf != firstSPF {
			return MP3Info{}, fmt.Errorf("inconsistent MP3 stream parameters at frame %d", totalFrames)
		}
		totalFrames++
		off += frameSize
	}
	audioFrames := totalFrames
	if hasXing {
		audioFrames--
	}
	if audioFrames < 1 {
		return MP3Info{}, fmt.Errorf("MP3 contains no audio frames")
	}
	if hasXingFrm && xingFrames != audioFrames {
		return MP3Info{}, fmt.Errorf("Xing/Info frame count %d does not match walked frames %d", xingFrames, audioFrames)
	}
	if hasXingByt && xingBytes != end-payloadStart {
		return MP3Info{}, fmt.Errorf("Xing/Info byte count %d does not match audio size %d", xingBytes, end-payloadStart)
	}
	out := MP3Info{
		SampleRate:      firstSR,
		Channels:        firstCh,
		SamplesPerFrame: firstSPF,
		AudioFrames:     audioFrames,
		HasXing:         hasXing,
	}
	totalSamples := uint64(audioFrames) * uint64(firstSPF)
	if hasGapless && uint64(delay+pad) < totalSamples {
		out.HasLameGapless = true
		out.ExactDecodedSamples = totalSamples - uint64(delay+pad)
	}
	return out, nil
}

// VerifyEncodedMP3 verifies MP3 frame integrity and sample completeness against input WAV metadata.
func VerifyEncodedMP3(stagePath string, inputWAV *WAVInfo) error {
	mp3, err := ParseMP3File(stagePath)
	if err != nil {
		return err
	}
	if inputWAV != nil {
		if mp3.Channels != inputWAV.Channels {
			return fmt.Errorf("encoded MP3 channels %d do not match input WAV %d", mp3.Channels, inputWAV.Channels)
		}
		expected := inputWAV.TotalSamples
		resampled := mp3.SampleRate != inputWAV.SampleRate
		if resampled {
			expected = (inputWAV.TotalSamples*uint64(mp3.SampleRate) + uint64(inputWAV.SampleRate)/2) / uint64(inputWAV.SampleRate)
		}
		if mp3.HasLameGapless {
			diff := mp3.ExactDecodedSamples - expected
			if expected > mp3.ExactDecodedSamples {
				diff = expected - mp3.ExactDecodedSamples
			}
			if (!resampled && diff != 0) || (resampled && diff > 64) {
				return fmt.Errorf("encoded MP3 samples %d do not match input WAV %d", mp3.ExactDecodedSamples, expected)
			}
		} else if uint64(mp3.AudioFrames)*uint64(mp3.SamplesPerFrame) < expected {
			return fmt.Errorf("encoded MP3 frame capacity is shorter than input WAV")
		}
	}
	return nil
}
