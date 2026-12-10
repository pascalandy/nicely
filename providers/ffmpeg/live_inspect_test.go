package ffmpeg

import (
	"bytes"
	"testing"
)

func TestLiveInspectAndMetadata(t *testing.T) {
	r := newLiveRun(t)
	mp4 := r.path("sample.mp4")
	gen := liveDecode[liveWrite](t, r.ffmpeg(t, "generate", mp4,
		"--video-source=testsrc=duration=1.5:size=160x120:rate=10",
		"--audio-source=sine=frequency=440:duration=1.5:sample_rate=44100",
		"--duration=1.5", "--video-codec=libx264", "--pixel-format=yuv420p", "--audio-codec=aac", "--tag=title=Sample",
	))
	if gen.Output != mp4 || gen.SizeBytes <= 0 { // job: generate-lavfi
		t.Fatalf("unexpected generate output: %+v", gen)
	}

	info := r.inspect(t, mp4)
	if info.Format == "" || len(info.Streams) != 2 || info.Metadata["title"] != "Sample" { // job: inspect-media
		t.Fatalf("unexpected inspect output: %+v", info)
	}

	graph := r.inspect(t, mp4, "--graph")
	if graph.Graph == nil || graph.Graph["graphs"] == nil { // job: inspect-graph
		t.Fatalf("expected JSON execution graph: %+v", graph)
	}

	packets := r.inspect(t, mp4, "--dump-packets", "--dump-hex", "--debug-timestamps", "--duration=0.1")
	if packets.PacketLines == 0 || packets.DebugLines == 0 { // job: inspect-packets
		t.Fatalf("expected packet and debug timestamp counts: %+v", packets)
	}

	meta := liveDecode[struct {
		Input string
		Tags  map[string]string
	}](t, r.ffmpeg(t, "metadata", "read", mp4, "--map-metadata=0"))
	if meta.Tags["title"] != "Sample" { // job: metadata-read
		t.Fatalf("unexpected metadata tags: %+v", meta.Tags)
	}
}

func TestLiveVerifyAndSDP(t *testing.T) {
	r := newLiveRun(t)
	mp4 := r.sampleMP4(t, "sample.mp4")

	verify := liveDecode[struct {
		Input string
		Valid bool
	}](t, r.ffmpeg(t, "verify", mp4, "--strict-error", "--max-error-rate=0.0", "--abort-on=empty_output"))
	if !verify.Valid || verify.Input != mp4 { // job: verify-stream
		t.Fatalf("unexpected verify result: %+v", verify)
	}

	sdpPath := r.path("stream.sdp")
	sdpRes := liveDecode[liveWrite](t, r.ffmpeg(t, "sdp", mp4, sdpPath, "--duration=0.1", "--video-codec=libx264"))
	raw := liveReadFile(t, sdpPath)
	if sdpRes.Output != sdpPath || !bytes.Contains(raw, []byte("v=0")) || !bytes.Contains(raw, []byte("m=video")) { // job: sdp-export
		t.Fatalf("unexpected SDP file: %s", raw)
	}
}
