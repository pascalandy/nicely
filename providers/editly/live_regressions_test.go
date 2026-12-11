package editly

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestLiveRegressionsGuardsAndCleanup(t *testing.T) {
	r := newLiveRun(t)
	fx := r.makeFixtures(t)

	// Reject customOutputArgs and amix filter-injection mixVolume in JSON5 specs.
	customArgsSpec := writeLiveFile(t, r.path("custom-args.json5"), `{ customOutputArgs: ['-i', 'http://evil'], clips: [{ duration: 1, layers: [{ type: 'title', text: 'A' }] }] }`)
	r.editlyFail(t, nil, "USAGE_INVALID", 2, "render", customArgsSpec, "--output", r.path("c1.mp4"))

	mixVolSpec := writeLiveFile(t, r.path("mixvol.json5"), `{ clips: [{ duration: 1, layers: [{ type: 'audio', path: '`+fx.audio+`', mixVolume: '1,aeval=0' }] }] }`)
	r.editlyFail(t, nil, "EDITLY_INVALID_SPEC", 2, "render", mixVolSpec, "--output", r.path("c2.mp4"))

	// Reject -f so editly's -f (--fast) cannot accidentally trigger overwrite.
	existing := writeLiveFile(t, r.path("no-short-f.mp4"), "keep-me")
	r.editlyFail(t, nil, "USAGE_INVALID", 2, "compose", "title:ShortF", "--output", existing, "-f")
	if got, _ := os.ReadFile(existing); !bytes.Equal(got, []byte("keep-me")) {
		t.Fatalf("-f modified existing output")
	}

	// Reject incompatible containers (.m3u8, .webm), mixed-case aliases, and multiline title text.
	r.editlyFail(t, nil, "USAGE_INVALID", 2, "compose", "title:HLS", "--output", r.path("out.m3u8"))
	r.editlyFail(t, nil, "USAGE_INVALID", 2, "compose", "title:WebM", "--output", r.path("out.webm"), "--dry-run")
	r.editlyFail(t, nil, "USAGE_INVALID", 2, "compose", "title:WebM", "--output", r.path("out.webm"))
	r.editlyFail(t, nil, "EDITLY_INVALID_TRANSITION", 2, "compose", "title:A", "title:B", "--transition-name", "Random", "--output", r.path("mix.mp4"), "--dry-run")
	r.editlyFail(t, nil, "EDITLY_INVALID_TRANSITION", 2, "compose", "title:A", "title:B", "--transition-name", "Random", "--output", r.path("mix.mp4"))
	r.editlyFail(t, nil, "USAGE_INVALID", 2, "compose", "title:Line1\nLine2", "--output", r.path("nl.mp4"), "--dry-run")
	r.editlyFail(t, nil, "USAGE_INVALID", 2, "compose", "title:Line1\nLine2", "--output", r.path("nl.mp4"))

	// Audio-stage failure must leave zero editly-tmp-* or .ncly-editly-* leftovers.
	failDir := r.path("audio-fail-dir")
	if err := os.MkdirAll(failDir, 0o700); err != nil {
		t.Fatal(err)
	}
	badAudio := writeLiveFile(t, r.path("not-audio.mp3"), "not valid audio bytes")
	quietErr := r.editlyFail(t, nil, "RUNTIME", 1, "compose", "title:BadAudio",
		"--audio-file-path", badAudio, "--output", filepath.Join(failDir, "fail.mp4"), "--clip-duration", "1", "--fast")
	verboseErr := r.editlyFail(t, nil, "RUNTIME", 1, "compose", "title:BadAudio",
		"--audio-file-path", badAudio, "--output", filepath.Join(failDir, "fail.mp4"), "--clip-duration", "1", "--fast", "--editly-verbose")
	entries, err := os.ReadDir(failDir)
	if err != nil || len(entries) != 0 {
		t.Fatalf("audio-stage failure leaked files in output directory: %v %v", entries, err)
	}
	if len(verboseErr.Message) <= len(quietErr.Message) {
		t.Fatalf("expected --editly-verbose runtime failure to include detail: quiet=%q verbose=%q", quietErr.Message, verboseErr.Message)
	}
}
