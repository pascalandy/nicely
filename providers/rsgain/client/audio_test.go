package client

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"
)

func fixtures(t *testing.T) map[string][]byte {
	t.Helper()
	raw, err := os.ReadFile("../live.json")
	if err != nil {
		t.Fatal(err)
	}
	var live struct{ Fixtures map[string][]byte }
	if err := json.Unmarshal(raw, &live); err != nil {
		t.Fatal(err)
	}
	return live.Fixtures
}

// sounds holds one file of each format, and the audio fixtures with tags.
var sounds = []string{
	"quiet.flac", "song.mp3", "song.mp2", "song.ogg", "song.opus", "song.m4a", "song.aiff", "song.wav",
	"tagged.flac", "tagged.mp3", "tagged.ogg", "tagged.opus", "tagged.m4a", "ape.mp3",
}

// TestCutFiles cuts each file at every length. Only an MPEG file can end between two frames.
func TestCutFiles(t *testing.T) {
	files := fixtures(t)
	for _, name := range sounds {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			b := files[name]
			if _, err := parse(name, append([]byte{}, b...)); err != nil {
				t.Fatal(err)
			}
			accepted := 0
			for n := range b {
				if _, err := parse(name, append([]byte{}, b[:n]...)); err == nil {
					accepted++
				}
			}
			if mpeg := strings.HasSuffix(name, ".mp3") || strings.HasSuffix(name, ".mp2"); accepted > 0 && !mpeg || accepted > 30 {
				t.Fatalf("accepted %d cut files", accepted)
			}
		})
	}
}

func TestDamagedSound(t *testing.T) {
	files := fixtures(t)
	for _, name := range []string{"quiet.flac", "song.ogg", "song.opus"} {
		for _, at := range []int{2, 3} {
			b := append([]byte{}, files[name]...)
			b[len(b)*(at-1)/at] ^= 0x10
			if _, err := parse(name, b); !errors.Is(err, errDamaged) {
				t.Errorf("%s: got %v", name, err)
			}
		}
	}
}

func TestTagsAndSound(t *testing.T) {
	files := fixtures(t)
	for _, format := range []string{"flac", "mp3", "ogg", "opus", "m4a"} {
		plain := "song." + format
		if format == "flac" {
			plain = "quiet.flac"
		}
		before, err := parse(plain, append([]byte{}, files[plain]...))
		if err != nil {
			t.Fatal(err)
		}
		after, err := parse("tagged."+format, append([]byte{}, files["tagged."+format]...))
		if err != nil {
			t.Fatal(err)
		}
		if len(before.tags) != 0 || len(after.tags["REPLAYGAIN_TRACK_GAIN"]) != 1 {
			t.Errorf("%s: tags %v, then %v", format, before.tags, after.tags)
		}
		if before.sound != after.sound {
			t.Errorf("%s: a change of tags changed the digest of the sound", format)
		}
	}
	loud, err := parse("loud.flac", files["loud.flac"])
	if err != nil {
		t.Fatal(err)
	}
	if quiet, _ := parse("quiet.flac", files["quiet.flac"]); quiet.sound == loud.sound {
		t.Error("two sounds have one digest")
	}
}

func TestSpecialTags(t *testing.T) {
	files := fixtures(t)
	if m, err := parse("ape.mp3", files["ape.mp3"]); err != nil || !m.apeGain || len(m.tags) != 0 {
		t.Errorf("APE tag: %+v, %v", m, err)
	}
	if m, err := parse("gain.opus", files["gain.opus"]); err != nil || m.headerGain != -1280 {
		t.Errorf("Opus header: %+v, %v", m, err)
	}
	if _, err := parse("song.ogg", files["song.opus"]); !errors.Is(err, errUnsupported) {
		t.Errorf("Opus in an Ogg file: %v", err)
	}
	// The ID3 chunk of a WAV file holds the same tag as an MP3 file.
	tag := files["tagged.mp3"][:id3Size(files["tagged.mp3"])]
	wav := append([]byte{}, files["song.wav"]...)
	wav = binary.LittleEndian.AppendUint32(append(wav, "ID3 "...), uint32(len(tag)))
	wav = append(wav, tag...)
	if len(tag)%2 == 1 {
		wav = append(wav, 0)
	}
	binary.LittleEndian.PutUint32(wav[4:], uint32(len(wav)-8))
	if m, err := parse("song.wav", wav); err != nil || m.tags["REPLAYGAIN_TRACK_GAIN"][0] != "16.13 dB" {
		t.Errorf("WAV: %+v, %v", m, err)
	}
}

func TestID3Text(t *testing.T) {
	frame := func(version byte, encoding byte, text string) []byte {
		body := append([]byte{encoding}, text...)
		b := binary.BigEndian.AppendUint32([]byte("TXXX"), uint32(len(body)))
		b = append(append(b, 0, 0), body...)
		return append([]byte{'I', 'D', '3', version, 0, 0, 0, 0, 0, byte(len(b))}, b...)
	}
	const name = "replaygain_track_gain"
	wide := func(s string, little bool) string {
		var b strings.Builder
		for _, c := range []byte(s) {
			if little {
				b.Write([]byte{c, 0})
			} else {
				b.Write([]byte{0, c})
			}
		}
		return b.String()
	}
	for label, tag := range map[string][]byte{
		"Latin-1":             frame(3, 0, name+"\x001 dB"),
		"UTF-8":               frame(4, 3, name+"\x001 dB\x00"),
		"UTF-16 little":       frame(3, 1, "\xff\xfe"+wide(name+"\x00", true)+"\xff\xfe"+wide("1 dB", true)),
		"UTF-16 without mark": frame(4, 2, wide(name+"\x001 dB", false)),
	} {
		tags := map[string][]string{}
		err := readID3(tag, tags)
		if got := tags["REPLAYGAIN_TRACK_GAIN"]; err != nil || len(got) != 1 || got[0] != "1 dB" {
			t.Errorf("%s: %v", label, tags)
		}
	}
}

func FuzzParse(f *testing.F) {
	for _, name := range []string{"a.flac", "a.mp3", "a.ogg", "a.opus", "a.m4a", "a.wav", "a.aiff"} {
		f.Add(name, []byte("fLaC\x80\x00\x00\x22ID3\x04OggSftypRIFF"))
	}
	f.Fuzz(func(_ *testing.T, name string, b []byte) {
		if readers[extension(name)] != nil {
			_, _ = parse(name, b)
		}
	})
}
