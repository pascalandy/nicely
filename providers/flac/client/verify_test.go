package client

import (
	"crypto/md5" //nolint:gosec // Matches RFC 9639 STREAMINFO MD5 test fixture.
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
)

func buildFLACFixture(pcm []byte, samples uint64, bps int, withMD5 bool) []byte {
	hdr := make([]byte, 44)
	copy(hdr[:4], "fLaC")
	hdr[4] = 0x80 // last metadata block, type 0 (STREAMINFO)
	hdr[7] = 34
	// sampleRate = 8000 (0x01f40 -> 20 bits: bytes 10, 11, high nibble of 12)
	hdr[8+10] = byte((8000 >> 12) & 0xff)
	hdr[8+11] = byte((8000 >> 4) & 0xff)
	hdr[8+12] = byte((8000&0x0f)<<4) | byte(((bps-1)>>4)&0x01)
	hdr[8+13] = byte(((bps-1)&0x0f)<<4) | byte((samples>>32)&0x0f)
	binary.BigEndian.PutUint32(hdr[8+14:8+18], uint32(samples&0xffffffff))
	if withMD5 {
		signed := append([]byte{}, pcm...)
		if bps == 8 {
			for i := range signed {
				signed[i] ^= 0x80
			}
		}
		sum := md5.Sum(signed) //nolint:gosec // Matches RFC 9639 STREAMINFO MD5.
		copy(hdr[8+18:8+34], sum[:])
	}
	// Minimal frame sync following last metadata block.
	hdr[42] = 0xff
	hdr[43] = 0xf8
	return hdr
}

func buildWAVFixture(pcm []byte, bps int, extraChunk bool) []byte {
	var extra []byte
	if extraChunk {
		// Odd-sized JUNK chunk ("odd") plus pad byte.
		extra = []byte{'J', 'U', 'N', 'K', 3, 0, 0, 0, 'o', 'd', 'd', 0}
	}
	riffPayload := 4 + 24 + len(extra) + 8 + len(pcm)
	buf := make([]byte, 0, 8+riffPayload)
	buf = append(buf, "RIFF"...)
	buf = binary.LittleEndian.AppendUint32(buf, uint32(riffPayload))
	buf = append(buf, "WAVEfmt "...)
	buf = binary.LittleEndian.AppendUint32(buf, 16)
	buf = binary.LittleEndian.AppendUint16(buf, 1)
	buf = binary.LittleEndian.AppendUint16(buf, 1)
	buf = binary.LittleEndian.AppendUint32(buf, 8000)
	buf = binary.LittleEndian.AppendUint32(buf, uint32(8000*(bps/8)))
	buf = binary.LittleEndian.AppendUint16(buf, uint16(bps/8))
	buf = binary.LittleEndian.AppendUint16(buf, uint16(bps))
	buf = append(buf, extra...)
	buf = append(buf, "data"...)
	buf = binary.LittleEndian.AppendUint32(buf, uint32(len(pcm)))
	buf = append(buf, pcm...)
	return buf
}

func TestVerifyEncodedAndDecodedAllBitDepths(t *testing.T) {
	dir := t.TempDir()
	for _, tc := range []struct {
		name string
		bps  int
		pcm  []byte
		samp uint64
	}{
		{"8-bit unsigned WAV", 8, []byte{0, 64, 128, 255}, 4},
		{"16-bit signed WAV", 16, []byte{0x00, 0x01, 0x02, 0x03, 0x04, 0x05, 0x06, 0x07}, 4},
		{"24-bit signed WAV", 24, []byte{0x01, 0x02, 0x03, 0x04, 0x05, 0x06}, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fp := filepath.Join(dir, tc.name+".flac")
			wp := filepath.Join(dir, tc.name+".wav")
			if err := os.WriteFile(fp, buildFLACFixture(tc.pcm, tc.samp, tc.bps, true), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(wp, buildWAVFixture(tc.pcm, tc.bps, true), 0o600); err != nil {
				t.Fatal(err)
			}
			si, err := VerifyEncodedFLAC(fp)
			if err != nil {
				t.Fatalf("VerifyEncodedFLAC failed: %v", err)
			}
			if err := VerifyDecodedWAV(wp, si); err != nil {
				t.Fatalf("VerifyDecodedWAV failed: %v", err)
			}
			bad := append([]byte{}, tc.pcm...)
			bad[0] ^= 0xff
			badWP := filepath.Join(dir, tc.name+"-bad.wav")
			if err := os.WriteFile(badWP, buildWAVFixture(bad, tc.bps, false), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := VerifyDecodedWAV(badWP, si); err == nil {
				t.Fatalf("expected MD5 mismatch for altered %s", tc.name)
			}
		})
	}
}

func TestVerifyRejectsTruncatedFLACAndAnalysis(t *testing.T) {
	dir := t.TempDir()
	shortFLAC := filepath.Join(dir, "short.flac")
	if err := os.WriteFile(shortFLAC, []byte("fLaC"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := VerifyEncodedFLAC(shortFLAC); err == nil {
		t.Fatal("expected error for 4-byte fLaC file")
	}
	si := StreamInfo{SampleRate: 8000, Channels: 1, BitsPerSample: 16, TotalSamples: 64}
	shortAna := filepath.Join(dir, "short.ana")
	if err := os.WriteFile(shortAna, []byte("frame="), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := VerifyAnalysisReport(shortAna, si); err == nil {
		t.Fatal("expected error for 6-byte frame= report")
	}
	validAna := filepath.Join(dir, "valid.ana")
	report := "frame=0\toffset=100\tbits=312\tblocksize=64\tsample_rate=8000\tchannels=1\tchannel_assignment=INDEPENDENT\n\tsubframe=0\twasted_bits=0\ttype=FIXED\n"
	if err := os.WriteFile(validAna, []byte(report), 0o600); err != nil {
		t.Fatal(err)
	}
	if total, err := VerifyAnalysisReport(validAna, si); err != nil || total != 64 {
		t.Fatalf("valid analysis report rejected: total=%d err=%v", total, err)
	}
}
