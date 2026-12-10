package ffmpeg

import (
	"slices"
	"testing"
)

func TestLiveListFormats(t *testing.T) {
	r := newLiveRun(t)
	type resp struct {
		Kind    string
		Count   int
		Formats []struct {
			Name   string
			Demux  bool
			Mux    bool
			Device bool
		}
	}
	all := liveDecode[resp](t, r.ffmpeg(t, "list", "formats"))
	if all.Kind != "all" || all.Count < 10 || len(all.Formats) != all.Count { // job: list-formats
		t.Fatalf("unexpected formats: %+v", all)
	}
	muxers := liveDecode[resp](t, r.ffmpeg(t, "list", "formats", "--kind=muxers"))
	if muxers.Kind != "muxers" || muxers.Count < 10 || !muxers.Formats[0].Mux { // job: list-muxers
		t.Fatalf("unexpected muxers: %+v", muxers)
	}
	demuxers := liveDecode[resp](t, r.ffmpeg(t, "list", "formats", "--kind=demuxers"))
	if demuxers.Kind != "demuxers" || demuxers.Count < 10 || !demuxers.Formats[0].Demux { // job: list-demuxers
		t.Fatalf("unexpected demuxers: %+v", demuxers)
	}
	devices := liveDecode[resp](t, r.ffmpeg(t, "list", "formats", "--kind=devices"))
	if devices.Kind != "devices" || devices.Count < 1 || !devices.Formats[0].Device { // job: list-devices
		t.Fatalf("unexpected devices: %+v", devices)
	}
}

func TestLiveListCodecs(t *testing.T) {
	r := newLiveRun(t)
	type resp struct {
		Kind   string
		Count  int
		Codecs []struct {
			Name      string
			MediaType string `json:"media_type"`
			Decode    bool
			Encode    bool
		}
	}
	all := liveDecode[resp](t, r.ffmpeg(t, "list", "codecs"))
	if all.Kind != "all" || all.Count < 10 || len(all.Codecs) != all.Count { // job: list-codecs
		t.Fatalf("unexpected codecs: %+v", all)
	}
	enc := liveDecode[resp](t, r.ffmpeg(t, "list", "codecs", "--kind=encoders"))
	if enc.Kind != "encoders" || enc.Count < 10 || !enc.Codecs[0].Encode { // job: list-encoders
		t.Fatalf("unexpected encoders: %+v", enc)
	}
	dec := liveDecode[resp](t, r.ffmpeg(t, "list", "codecs", "--kind=decoders"))
	if dec.Kind != "decoders" || dec.Count < 10 || !dec.Codecs[0].Decode { // job: list-decoders
		t.Fatalf("unexpected decoders: %+v", dec)
	}
}

func TestLiveListFiltersAndFormats(t *testing.T) {
	r := newLiveRun(t)
	filters := liveDecode[struct {
		Count   int
		Filters []struct{ Name, IO string }
	}](t, r.ffmpeg(t, "list", "filters"))
	if filters.Count < 20 || len(filters.Filters) != filters.Count { // job: list-filters
		t.Fatalf("unexpected filters count: %d", filters.Count)
	}

	pix := liveDecode[struct {
		Count        int
		PixelFormats []struct{ Name string } `json:"pixel_formats"`
	}](t, r.ffmpeg(t, "list", "pixel-formats"))
	if pix.Count < 10 || len(pix.PixelFormats) != pix.Count { // job: list-pixel-formats
		t.Fatalf("unexpected pixel formats count: %d", pix.Count)
	}

	sf := liveDecode[struct {
		Count         int
		SampleFormats []struct {
			Name  string
			Depth int
		} `json:"sample_formats"`
	}](t, r.ffmpeg(t, "list", "sample-formats"))
	if sf.Count < 5 || sf.SampleFormats[0].Depth <= 0 { // job: list-sample-formats
		t.Fatalf("unexpected sample formats: %+v", sf)
	}

	cl := liveDecode[struct {
		Channels []struct{ Name string }
		Layouts  []struct{ Name string }
	}](t, r.ffmpeg(t, "list", "channel-layouts"))
	if len(cl.Channels) < 5 || len(cl.Layouts) < 5 { // job: list-channel-layouts
		t.Fatalf("unexpected channel layouts: %+v", cl)
	}
}

func TestLiveListTablesAndDevices(t *testing.T) {
	r := newLiveRun(t)
	bsfs := liveDecode[struct {
		Count            int
		BitstreamFilters []string `json:"bitstream_filters"`
	}](t, r.ffmpeg(t, "list", "bitstream-filters"))
	if bsfs.Count < 5 || !slices.Contains(bsfs.BitstreamFilters, "h264_mp4toannexb") { // job: list-bitstream-filters
		t.Fatalf("unexpected bsfs: %+v", bsfs)
	}

	protos := liveDecode[struct{ Input, Output []string }](t, r.ffmpeg(t, "list", "protocols"))
	if !slices.Contains(protos.Input, "file") || !slices.Contains(protos.Output, "file") { // job: list-protocols
		t.Fatalf("unexpected protocols: %+v", protos)
	}

	disps := liveDecode[struct {
		Count        int
		Dispositions []string
	}](t, r.ffmpeg(t, "list", "dispositions"))
	if disps.Count < 5 || !slices.Contains(disps.Dispositions, "default") { // job: list-dispositions
		t.Fatalf("unexpected dispositions: %+v", disps)
	}

	colors := liveDecode[struct {
		Count  int
		Colors []struct{ Name, Hex string }
	}](t, r.ffmpeg(t, "list", "colors"))
	if colors.Count < 20 || colors.Colors[0].Hex[0] != '#' { // job: list-colors
		t.Fatalf("unexpected colors: %+v", colors)
	}

	hw := liveDecode[struct {
		Count    int
		HWAccels []string
	}](t, r.ffmpeg(t, "list", "hwaccels"))
	if hw.Count < 1 || len(hw.HWAccels) != hw.Count { // job: list-hwaccels
		t.Fatalf("unexpected hwaccels: %+v", hw)
	}

	type epResp struct {
		Device    string
		Count     int
		Endpoints []struct{ Name string }
	}
	sources := liveDecode[epResp](t, r.ffmpeg(t, "list", "sources", "alsa"))
	if sources.Device != "alsa" || sources.Count < 1 { // job: list-sources
		t.Fatalf("unexpected alsa sources: %+v", sources)
	}
	sinks := liveDecode[epResp](t, r.ffmpeg(t, "list", "sinks", "alsa"))
	if sinks.Device != "alsa" || sinks.Count < 1 { // job: list-sinks
		t.Fatalf("unexpected alsa sinks: %+v", sinks)
	}
}
