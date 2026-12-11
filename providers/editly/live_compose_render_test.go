package editly

import (
	"os"
	"testing"
)

func TestLiveComposeDefault(t *testing.T) {
	r := newLiveRun(t)
	got := r.editlyOK(t, nil, "compose", "title:Default")
	if got.Output != "./editly-out.mp4" || got.Format != "mp4" || got.SizeBytes <= 0 {
		t.Fatalf("unexpected default compose output: %#v", got)
	}
	info := r.probe(t, r.path("editly-out.mp4"))
	if !info.hasCodecType("video") {
		t.Fatalf("expected video stream in default output: %#v", info)
	}
}

func TestLiveComposeOut(t *testing.T) {
	r := newLiveRun(t)
	fx := r.makeFixtures(t)
	outGif := r.path("anim.gif")
	got := r.editlyOK(t, nil, "compose", fx.image, "--output", outGif)
	if got.Output != outGif || got.Format != "gif" || got.SizeBytes <= 0 {
		t.Fatalf("unexpected compose --output gif result: %#v", got)
	}
	info := r.probe(t, outGif)
	if info.Format.FormatName != "gif" || len(info.Streams) == 0 || info.Streams[0].CodecName != "gif" {
		t.Fatalf("expected gif stream, got %#v", info)
	}
}

func TestLiveComposeAudioFont(t *testing.T) {
	r := newLiveRun(t)
	fx := r.makeFixtures(t)
	out := r.path("audio-font.mp4")
	got := r.editlyOK(t, nil, "compose", "title:AudioFont", fx.image,
		"--output", out, "--audio-file-path", fx.audio, "--font-path", fx.font,
		"--clip-duration", "1", "--fast")
	if got.Output != out || got.SizeBytes <= 0 {
		t.Fatalf("unexpected compose audio+font result: %#v", got)
	}
	info := r.probe(t, out)
	if !info.hasCodecType("video") || !info.hasCodecType("audio") {
		t.Fatalf("expected video and audio streams: %#v", info)
	}
}

func TestLiveRenderJSON(t *testing.T) {
	r := newLiveRun(t)
	fx := r.makeFixtures(t)
	specOut := r.path("from-json5.mp4")
	specPath := writeLiveFile(t, r.path("storyboard.json5"), `{
		// JSON5 comments, single quotes, and trailing commas
		outPath: '`+specOut+`',
		fast: true,
		clips: [
			{ duration: 1, layers: [{ type: 'image', path: '`+fx.image+`' }] },
			{ duration: 1, layers: [{ type: 'title', text: 'Rendered' }] },
		],
	}`)
	got := r.editlyOK(t, nil, "render", specPath)
	if got.Output != specOut || got.Format != "mp4" || !got.Fast || got.SizeBytes <= 0 {
		t.Fatalf("unexpected render JSON5 result: %#v", got)
	}
	info := r.probe(t, specOut)
	if !info.hasCodecType("video") {
		t.Fatalf("expected video stream in JSON5 render: %#v", info)
	}
}

func TestLiveRenderJSONOut(t *testing.T) {
	r := newLiveRun(t)
	fx := r.makeFixtures(t)
	unusedOut := r.path("unused-from-spec.mp4")
	overrideGif := r.path("override.gif")
	specPath := writeLiveFile(t, r.path("override.json5"), `{
		outPath: '`+unusedOut+`',
		fast: true,
		clips: [
			{ duration: 1, layers: [{ type: 'image', path: '`+fx.image+`' }] },
		],
	}`)
	got := r.editlyOK(t, nil, "render", specPath, "--output", overrideGif)
	if got.Output != overrideGif || got.Format != "gif" || got.SizeBytes <= 0 {
		t.Fatalf("unexpected render --output gif result: %#v", got)
	}
	if _, err := os.Stat(unusedOut); !os.IsNotExist(err) {
		t.Fatalf("spec outPath should not be created when --output overrides it: %v", err)
	}
	info := r.probe(t, overrideGif)
	if info.Format.FormatName != "gif" {
		t.Fatalf("expected gif format, got %#v", info)
	}
}

func TestLiveReadmeFastAudio(t *testing.T) {
	r := newLiveRun(t)
	fx := r.makeFixtures(t)
	out := r.path("readme-fast-audio.mp4")
	got := r.editlyOK(t, nil, "compose", "title:My video", fx.video, fx.image, "title:THE END",
		"--fast", "--audio-file-path", fx.audio, "--clip-duration", "1", "--output", out)
	if !got.Fast || got.Width != 250 || got.FPS != 15 || got.SizeBytes <= 0 {
		t.Fatalf("unexpected README fast+audio result: %#v", got)
	}
	info := r.probe(t, out)
	if !info.hasCodecType("video") || !info.hasCodecType("audio") {
		t.Fatalf("expected video and audio streams: %#v", info)
	}
}

func TestLiveReadmeFastKeepAudioOut(t *testing.T) {
	r := newLiveRun(t)
	fx := r.makeFixtures(t)
	outGif := r.path("readme-keep-audio.gif")
	specPath := writeLiveFile(t, r.path("readme-render.json5"), `{
		clips: [
			{ layers: [{ type: 'video', path: '`+fx.video+`' }] },
		],
	}`)
	got := r.editlyOK(t, nil, "render", specPath, "--fast", "--keep-source-audio", "--output", outGif)
	if !got.Fast || got.Format != "gif" || got.Output != outGif || got.SizeBytes <= 0 {
		t.Fatalf("unexpected README fast+keep-source-audio+out result: %#v", got)
	}
	info := r.probe(t, outGif)
	if info.Format.FormatName != "gif" {
		t.Fatalf("expected gif format, got %#v", info)
	}
}
