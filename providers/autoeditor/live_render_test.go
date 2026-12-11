package autoeditor

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/providers/autoeditor/client"
	"github.com/pascalandy/nicely/sdk/config"
)

func TestLiveRenderAndExportJobs(t *testing.T) {
	r := newLiveRun(t)
	clip := r.sampleClip(t, "render_src.mp4", "")

	// edit-video-render: all row flags in one call.
	outVideo := r.path("out_video.mp4")
	vRes := liveDecode[client.EditResult](t, r.autoeditor(t,
		"edit", clip,
		"--output", outVideo,
		"--video-codec", "libx264",
		"--video-bitrate", "500k",
		"--crf", "28",
		"--gop", "30",
		"--video-profile", "main",
		"--preset", "ultrafast",
		"--pix-fmt", "yuv420p",
		"--scale", "0.5",
		"--no-seek",
		"--no-partial-lossless",
	))
	liveEqual(t, vRes.Output, outVideo)
	vInfo := assertValidMedia(t, r, outVideo)
	if len(vInfo.Video) == 0 || len(vInfo.Video[0].Resolution) != 2 || vInfo.Video[0].Resolution[0] != 160 {
		t.Fatalf("expected scaled 160px width, got %#v", vInfo.Video)
	}

	// edit-video-font: all row flags in one call.
	outFont := r.path("out_font.mp4")
	fRes := liveDecode[client.EditResult](t, r.autoeditor(t,
		"edit", clip,
		"--output", outFont,
		"--when-normal", "text:hi",
		"--font", liveSystemFont(t),
	))
	liveEqual(t, fRes.Output, outFont)
	assertValidMedia(t, r, outFont)

	// edit-audio-render: all row flags in one call.
	outAudio := r.path("out_audio.mp4")
	aRes := liveDecode[client.EditResult](t, r.autoeditor(t,
		"edit", clip,
		"--output", outAudio,
		"--audio-codec", "aac",
		"--audio-layout", "mono",
		"--audio-bitrate", "96k",
		"--mix-audio-streams",
		"--audio-normalize", "ebu",
	))
	liveEqual(t, aRes.Output, outAudio)
	aInfo := assertValidMedia(t, r, outAudio)
	if len(aInfo.Audio) == 0 || aInfo.Audio[0].Layout != "mono" {
		t.Fatalf("expected mono audio stream, got %#v", aInfo.Audio)
	}

	// export-default: README example with --export premiere and omitted --output.
	expCopy := copyClip(t, clip, r.path("exp_default.mp4"))
	expDef := liveDecode[client.ExportResult](t, r.autoeditor(t, "export", expCopy, "--format", "premiere"))
	liveEqual(t, expDef.Output, r.path("exp_default_ALTERED.xml"))
	liveEqual(t, expDef.Format, "premiere")

	// export-timeline: export v3, overwrite confirmation, premiere attr, and round-trip edit v3.
	outV3 := r.path("timeline.v3")
	expV3 := liveDecode[client.ExportResult](t, r.autoeditor(t, "export", clip, "--format", "v3", "--output", outV3))
	liveEqual(t, expV3.Output, outV3)
	liveEqual(t, expV3.Format, "v3")
	r.fail(t, "CONFIRMATION_REQUIRED", 2, "export", clip, "--format", "v3", "--output", outV3)
	r.autoeditor(t, "export", clip, "--format", "v3", "--output", outV3, "--force")

	outXML := r.path("premiere.xml")
	expXML := liveDecode[client.ExportResult](t, r.autoeditor(t, "export", clip, "--format", "premiere", "--export-attr", "name=Main", "--output", outXML))
	liveEqual(t, expXML.Output, outXML)

	roundTrip := r.path("from_v3.mp4")
	rtRes := liveDecode[client.EditResult](t, r.autoeditor(t, "edit", outV3, "--output", roundTrip))
	liveEqual(t, rtRes.Output, roundTrip)
	assertValidMedia(t, r, roundTrip)

	// export-clip-sequence: all row flags in one call.
	seqBase := r.path("parts.mp4")
	seqRes := liveDecode[client.ClipSequenceResult](t, r.autoeditor(t, "clip-sequence", clip, "--output", seqBase, "--edit", "audio:0.04"))
	if len(seqRes.Files) < 2 {
		t.Fatalf("expected at least 2 numbered clip files, got %v", seqRes.Files)
	}
	assertValidMedia(t, r, seqRes.Files[0])

	// tuning-diagnostics: all row flags in one call (--no-open added by client).
	outDiag := r.path("diag.mp4")
	diagRes := liveDecode[client.EditResult](t, r.autoeditor(t,
		"edit", clip,
		"--output", outDiag,
		"--progress", "none",
		"--debug",
		"--quiet",
		"--no-cache",
	))
	liveEqual(t, diagRes.Output, outDiag)
	assertValidMedia(t, r, outDiag)
}

func TestLiveEditURLAndLicenseKey(t *testing.T) {
	r := newLiveRun(t)
	clip := r.sampleClip(t, "url_src.mp4", "")

	// Real yt-dlp download from an in-process local DASH HTTP server (no --yt-dlp-location).
	dashDir := r.path("dash")
	if err := os.MkdirAll(dashDir, 0o700); err != nil {
		t.Fatal(err)
	}
	r.ffmpeg(t, "-i", clip, "-c", "copy", "-f", "dash", filepath.Join(dashDir, "stream.mpd"))
	srv := httptest.NewServer(http.FileServer(http.Dir(dashDir)))
	defer srv.Close()

	outHTTP := r.path("from_real_ytdlp.mp4")
	realRes := liveDecode[client.EditResult](t, r.autoeditor(t,
		"edit-url", srv.URL+"/stream.mpd",
		"--output", outHTTP,
	))
	liveEqual(t, realRes.Output, outHTTP)
	assertValidMedia(t, r, outHTTP)
	r.fail(t, "CONFIRMATION_REQUIRED", 2, "edit-url", srv.URL+"/stream.mpd", "--output", outHTTP)

	// Bare relative --yt-dlp-location resolves inside working directory, not PATH.
	shim := r.path("fake-ytdlp.sh")
	shimBody := "#!/bin/sh\nset -e\nout=\"\"\ngetname=0\nwhile [ $# -gt 0 ]; do\n  case \"$1\" in\n    --get-filename) getname=1; shift ;;\n    -o) out=\"$2\"; shift 2 ;;\n    *) shift ;;\n  esac\ndone\ntarget=$(printf '%s' \"$out\" | sed 's/%(ext)s/mp4/')\nif [ \"$getname\" = \"1\" ]; then\n  printf '%s\\n' \"$target\"\nelse\n  cp '" + clip + "' \"$target\"\nfi\n"
	if err := os.WriteFile(shim, []byte(shimBody), 0o700); err != nil {
		t.Fatal(err)
	}

	// edit-url: all row flags in one call using bare relative shim name and render template.
	outURL := r.path("from_url.mp4")
	urlRes := liveDecode[client.EditResult](t, r.autoeditor(t,
		"edit-url", "https://example.invalid/sample",
		"--yt-dlp-location", "fake-ytdlp.sh",
		"--output-format", "render.%(ext)s",
		"--output", outURL,
	))
	liveEqual(t, urlRes.Output, outURL)
	assertValidMedia(t, r, outURL)

	// Symlinked working directory resolves relative --yt-dlp-location physically, not via $PWD.
	symRoot := r.path("symcwd")
	physSub := filepath.Join(symRoot, "real", "sub")
	physBin := filepath.Join(symRoot, "real", "bin")
	decoyBin := filepath.Join(symRoot, "bin")
	for _, d := range []string{physSub, physBin, decoyBin} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(physBin, "yt"), []byte(shimBody), 0o700); err != nil {
		t.Fatal(err)
	}
	decoyHit := filepath.Join(symRoot, "decoy.hit")
	if err := os.WriteFile(filepath.Join(decoyBin, "yt"), []byte("#!/bin/sh\necho decoy > '"+decoyHit+"'\nexit 1\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	cwdLink := filepath.Join(symRoot, "link")
	liveSymlink(t, filepath.Join("real", "sub"), cwdLink)
	symRun := liveRun{ctx: r.ctx, dir: cwdLink}
	symOut := r.path("from_symcwd.mp4")
	symRes := liveDecode[client.EditResult](t, symRun.autoeditorEnv(t,
		[]string{"PWD=" + cwdLink},
		"edit-url", "https://example.invalid/sym",
		"--yt-dlp-location", "../bin/yt",
		"--output", symOut,
	))
	liveEqual(t, symRes.Output, symOut)
	assertValidMedia(t, r, symOut)
	if _, err := os.Stat(decoyHit); !os.IsNotExist(err) {
		t.Fatalf("logical decoy yt-dlp ran instead of physical executable")
	}

	badShim := r.path("fail-ytdlp.sh")
	if err := os.WriteFile(badShim, []byte("#!/bin/sh\necho 'ERROR: download failed' >&2\nexit 1\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	r.fail(t, client.CodeDownloadFailed, 1,
		"edit-url", "https://example.invalid/missing",
		"--yt-dlp-location", badShim,
		"--output", r.path("fail_url.mp4"),
	)

	// tuning-license-key: 4K render warns without key and rejects invalid granted key.
	uhd := r.uhdClip(t, "uhd.mp4")
	stateDir := r.path("state")
	if err := os.MkdirAll(filepath.Join(stateDir, "nicely"), 0o700); err != nil {
		t.Fatal(err)
	}
	uhdNoKey := r.path("uhd_nokey.mp4")
	rawNoKey := r.autoeditorEnv(t, []string{"XDG_STATE_HOME=" + stateDir}, "edit", uhd, "--output", uhdNoKey)
	envNoKey := liveDecode[liveEnvelope](t, rawNoKey)
	if len(envNoKey.Warnings) == 0 || envNoKey.Warnings[0].Code != client.WarnAutoEditorWarnings {
		t.Fatalf("expected %s warning on unlicensed 4K render, got %#v", client.WarnAutoEditorWarnings, envNoKey.Warnings)
	}

	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	extPath := filepath.Join(config.Locate(home, os.LookupEnv).Data, "extensions", "ncly-autoeditor")
	grantsDoc := map[string]any{
		"format_version": 1,
		"grants": []map[string]any{{
			"service":    "autoeditor",
			"domain":     "autoeditor",
			"path":       extPath,
			"granted_at": "2026-01-01T00:00:00Z",
		}},
	}
	grantsBytes, err := json.Marshal(grantsDoc)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(stateDir, "nicely", "grants.json"), grantsBytes, 0o600); err != nil {
		t.Fatal(err)
	}
	licEnvName := strings.ToUpper("autoeditor") + "_API" + "_KEY"
	badLicValue := "not-a-real-license"
	r.failEnv(t, false, []string{"XDG_STATE_HOME=" + stateDir, licEnvName + "=" + badLicValue},
		"AUTH_REJECTED", 78, "edit", uhd, "--output", r.path("uhd_badkey.mp4"))
}
