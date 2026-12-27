package client

import (
	"os"
	"testing"
)

// The fixtures are 100 ms of a synthetic 440 Hz tone at 16 kHz, encoded
// with ffmpeg. Tests only need the files, never the encoder.
func TestCompressedAudio(t *testing.T) {
	for _, ext := range []string{"flac", "ogg", "mp3", "libopus.ogg", "pcm_alaw.wav", "pcm_mulaw.wav", "adpcm_ms.wav", "adpcm_ima_wav.wav"} {
		t.Run(ext, func(t *testing.T) {
			path := "testdata/tone." + ext
			data, err := os.ReadFile(path)
			if err != nil || !validAudio(path) {
				t.Fatal("valid audio rejected", err)
			}
			bad := t.TempDir() + "/damaged"
			check := func(label string, b []byte) {
				t.Helper()
				if err := os.WriteFile(bad, b, 0o600); err != nil {
					t.Fatal(err)
				}
				if validAudio(bad) {
					t.Fatal(label)
				}
			}
			check("partial frame", data[:len(data)-1])
			check("half recording", data[:len(data)/2])
			check("trailing bytes", append(data, 0))
			switch ext {
			case "mp3":
				// Last frame is MPEG-2 Layer III, 24 kb/s at 16 kHz.
				check("Xing frame count", data[:len(data)-108])
			case "flac", "ogg", "libopus.ogg":
				data[len(data)-1] ^= 1
				check("checksum", data)
			}
		})
	}
}
