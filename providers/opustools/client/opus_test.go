package client

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// oggPage holds one packet of fewer than 255*255 bytes.
func oggPage(flags byte, granule int64, number uint32, packets ...string) string {
	var sizes, body []byte
	for _, p := range packets {
		sizes = append(sizes, bytes.Repeat([]byte{255}, len(p)/255)...)
		sizes = append(sizes, byte(len(p)%255))
		body = append(body, p...)
	}
	b := append([]byte("OggS\x00"), flags)
	b = binary.LittleEndian.AppendUint64(b, uint64(granule))
	b = binary.LittleEndian.AppendUint32(b, 7)
	b = binary.LittleEndian.AppendUint32(b, number)
	b = append(b, 0, 0, 0, 0, byte(len(sizes)))
	b = append(append(b, sizes...), body...)
	binary.LittleEndian.PutUint32(b[22:], pageCRC(b))
	return string(b)
}

const (
	opusHead = "OpusHead\x01\x01\x38\x01\x40\x1f\x00\x00\x00\x00\x00"
	opusTags = "OpusTags\x01\x00\x00\x00v\x01\x00\x00\x00\x03\x00\x00\x00a=b"
	// packet20 is one frame of 20 ms.
	packet20 = "\xf8abc"
)

func heads() string { return oggPage(pageFirst, 0, 0, opusHead) + oggPage(0, 0, 1, opusTags) }

func TestReadOpus(t *testing.T) {
	whole := heads() + oggPage(pageLast, 1900, 2, packet20, packet20)
	late := heads() + oggPage(0, 96960, 2, packet20) + oggPage(pageLast, 97920, 3, packet20)
	for name, tc := range map[string]struct {
		data   string
		strict bool
		want   error
		links  int
		length int64
	}{
		"whole":            {whole, true, nil, 1, 1588},
		"chain":            {whole + whole, true, nil, 2, 1588},
		"later start":      {late, true, nil, 1, 1608},
		"bytes after":      {whole + "junk", false, nil, 1, 1588},
		"page after bytes": {whole + "junk" + whole, false, errDamaged, 0, 0},
		"page after byte":  {whole + "O" + whole, false, errDamaged, 0, 0},
		"bytes after, bad": {whole + "junk", true, errDamaged, 0, 0},
		"no end":           {heads() + oggPage(0, 960, 2, packet20), false, errCut, 0, 0},
		"cut page":         {whole[:len(whole)-1], false, errCut, 0, 0},
		"missing page":     {heads() + oggPage(pageLast, 960, 3, packet20), false, errDamaged, 0, 0},
		"gap in time":      {heads() + oggPage(0, 960, 2, packet20) + oggPage(pageLast, 9600, 3, packet20), false, errDamaged, 0, 0},
		"negative length":  {heads() + oggPage(pageLast, 100, 2, packet20), false, errDamaged, 0, 0},
		"empty packet":     {heads() + oggPage(pageLast, 960, 2, ""), false, errDamaged, 0, 0},
		"no tags":          {oggPage(pageFirst, 0, 0, opusHead) + oggPage(pageLast, 960, 1, packet20), false, errDamaged, 0, 0},
		"cut tags":         {oggPage(pageFirst, 0, 0, opusHead) + oggPage(0, 0, 1, opusTags[:20]), false, errDamaged, 0, 0},
		"other codec":      {oggPage(pageFirst, 0, 0, "\x01vorbis"), false, errUnsupported, 0, 0},
		"two streams":      {oggPage(pageFirst, 0, 0, opusHead) + oggPage(pageFirst, 0, 0, "video"), false, errUnsupported, 0, 0},
		"text":             {"no sound", false, errUnsupported, 0, 0},
		"nothing":          {"", false, errUnsupported, 0, 0},
	} {
		links, err := readOpus(strings.NewReader(tc.data), tc.strict)
		if !errors.Is(err, tc.want) || err == nil && (len(links) != tc.links || links[0].Length != tc.length) {
			t.Errorf("%s: %v, %d links", name, err, len(links))
		}
	}
}

// TestDamagedOpus cuts a file of opusenc at every length, and changes each of its bytes.
func TestDamagedOpus(t *testing.T) {
	data, err := os.ReadFile("../testdata/tone.opus")
	if err != nil {
		t.Fatal(err)
	}
	links, err := readOpus(bytes.NewReader(data), true)
	if err != nil || links[0].Length != 4800 || links[0].Packets != 6 || links[0].Rate != 8000 || links[0].Serial != 7 || links[0].Comments[1] != "title=Tone" {
		t.Fatalf("%+v %v", links, err)
	}
	for n := range data {
		if _, err := readOpus(bytes.NewReader(data[:n]), false); err == nil {
			t.Errorf("a cut at %d passes", n)
		}
		changed := bytes.Clone(data)
		changed[n] ^= 0xff
		if _, err := readOpus(bytes.NewReader(changed), false); err == nil {
			t.Errorf("a changed byte at %d passes", n)
		}
	}
}

func TestPacketSamples(t *testing.T) {
	for packet, want := range map[string]int{"": 0, "\x18": 2880, "\x60": 480, "\x80": 120, "\xf8": 960, "\xf9": 1920, "\xfb\x03": 2880, "\xfb": 0, "\xfb\x07": 0, "\xfb\x00": 0} {
		if got := packetSamples([]byte(packet)); got != want {
			t.Errorf("%q: %d", packet, got)
		}
	}
}

func TestPlan(t *testing.T) {
	link := func(channels, rate int, length int64) *Link {
		return &Link{Channels: channels, Rate: rate, Length: length}
	}
	for name, tc := range map[string]struct {
		links                  []*Link
		request                DecodeRequest
		channels, rate, frames int
	}{
		"plain":           {[]*Link{link(1, 8000, 48000)}, DecodeRequest{}, 1, 8000, 8000},
		"unknown rate":    {[]*Link{link(1, 0, 48000)}, DecodeRequest{}, 1, 48000, 48000},
		"low rate":        {[]*Link{link(1, 100, 480)}, DecodeRequest{}, 1, 48000, 480},
		"rounded down":    {[]*Link{link(2, 44100, 13437)}, DecodeRequest{}, 2, 44100, 12345},
		"mixed chain":     {[]*Link{link(2, 48000, 960), link(1, 8000, 960)}, DecodeRequest{}, 2, 48000, 1920},
		"chain, surround": {[]*Link{link(1, 8000, 960), link(6, 8000, 960)}, DecodeRequest{}, 2, 8000, 320},
		"chosen":          {[]*Link{link(6, 48000, 960)}, DecodeRequest{Rate: "16000", Stereo: true}, 2, 16000, 320},
	} {
		d, err := tc.request.plan(tc.links)
		if err != nil || d.Channels != tc.channels || d.Rate != tc.rate || d.Frames != int64(tc.frames) {
			t.Errorf("%s: %+v %v", name, d, err)
		}
	}
	var refused *UsageError
	if _, err := (DecodeRequest{Format: "wav"}).plan([]*Link{link(2, 48000, 1<<29)}); !errors.As(err, &refused) || refused.Hint != "wav_size" {
		t.Error(err)
	}
}

// TestHideTags gives tags that look like lines of opusinfo.
func TestHideTags(t *testing.T) {
	facts, err := os.ReadFile("../testdata/info.txt")
	if err != nil {
		t.Fatal(err)
	}
	const tag = "words=one\n\ttwo\nNew logical stream (#2, serial: 00000001): type opus\nOpus stream 1:\n\tChannels: 9\nWARNING: three"
	tags := "OpusTags\x01\x00\x00\x00v\x02\x00\x00\x00" + string(binary.LittleEndian.AppendUint32(nil, uint32(len(tag)))) + tag + "\x03\x00\x00\x00a=b"
	path := filepath.Join(t.TempDir(), "x.opus")
	if err := os.WriteFile(path, []byte(oggPage(pageFirst, 0, 0, opusHead)+oggPage(0, 0, 1, tags)), 0o600); err != nil {
		t.Fatal(err)
	}
	text, hidden, err := hideTags(path, strings.Replace(string(facts), "title=Tone\n", tag+"\n\ta=b\n", 1))
	if err != nil {
		t.Fatal(err)
	}
	list, err := parseStreams(text, hidden)
	if err != nil || len(list) != 1 || list[0].Channels != 1 || len(list[0].Comments) != 4 || list[0].Comments[1] != tag || list[0].Comments[2] != "a=b" {
		t.Errorf("%+v %v", list, err)
	}
}

func TestPictureText(t *testing.T) {
	block := func(media, description, data string, colors uint32) string {
		b := binary.BigEndian.AppendUint32(nil, 3)
		for _, s := range []string{media, description} {
			b = append(binary.BigEndian.AppendUint32(b, uint32(len(s))), s...)
		}
		for _, n := range []uint32{300, 200, 24, colors, uint32(len(data))} {
			b = binary.BigEndian.AppendUint32(b, n)
		}
		return "metadata_block_picture=" + base64.StdEncoding.EncodeToString(append(b, data...))
	}
	for tag, want := range map[string]string{
		block("image/png", "one\n\ttwo", "12345", 0): "metadata_block_picture=3|image/png|one\n\ttwo|300x200x24|<5 bytes of image data>",
		block("image/gif", "", "123", 16):            "metadata_block_picture=3|image/gif||300x200x24/16|<3 bytes of image data>",
		block("-->", "x", "http://x", 0):             "metadata_block_picture=3|-->|x|300x200x24|http://x",
		"METADATA_BLOCK_PICTURE=AAAA":                "", "METADATA_BLOCK_PICTURE=?": "", "title=x": "",
	} {
		if got, ok := pictureText(tag); ok != (want != "") || ok && got != want {
			t.Errorf("%q: %q %v", tag, got, ok)
		}
	}
}

func TestInspectOpus(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x.opus")
	for head, want := range map[string]bool{opusHead: true, "OpusHead\x01\x09\x38\x01\x40\x1f\x00\x00\x00\x00\xff": false, "OpusHead\x01\x02\x38\x01\x40\x1f\x00\x00\x00\x00\x02": false} {
		data := oggPage(pageFirst, 0, 0, head) + oggPage(0, 0, 1, opusTags) + oggPage(pageLast, 960, 2, packet20)
		if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
		_, err := inspectOpus(path)
		var refused *FileError
		if (err == nil) != want || !want && (!errors.As(err, &refused) || refused.Code != CodeFormatUnsupported) {
			t.Errorf("%q: %v", head, err)
		}
	}
}

func TestStreams(t *testing.T) {
	facts, err := os.ReadFile("../testdata/info.txt")
	if err != nil {
		t.Fatal(err)
	}
	// The words of a song can hold the title of the facts.
	text := strings.Replace(string(facts), "title=Tone", "title=one\nOpus stream 1:\ntwo", 1)
	list, err := parseStreams(text, nil)
	if err != nil || len(list) != 1 || list[0].Comments[1] != "title=one\nOpus stream 1:\ntwo" || list[0].Serial != 7 || list[0].Seconds != 0.1 || list[0].Rate != 8000 {
		t.Errorf("%+v %v", list, err)
	}
	empty := "New logical stream (#1, serial: 00000005): type opus\nWARNING: EOS not set on stream 1 (normal for live streams)\nOpus stream 1:\n\tWARNING: stream 1 is empty\n"
	if list, err := parseStreams(empty, nil); err != nil || len(list) != 1 || !list[0].Empty {
		t.Errorf("%+v %v", list, err)
	}
}
