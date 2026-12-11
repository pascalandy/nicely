package subliminal

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/pascalandy/nicely/providers/subliminal/client"
)

func TestLiveEdgeCasesAndSchema(t *testing.T) {
	r := newLiveRun(t)
	vidDir := filepath.Join(r.dir, "videos")
	outDir := filepath.Join(r.dir, "subs")
	for _, d := range []string{vidDir, outDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	video := filepath.Join(vidDir, "The.Big.Bang.Theory.S01E01.720p.HDTV.x264.mkv")
	existingSub := filepath.Join(outDir, "The.Big.Bang.Theory.S01E01.720p.HDTV.x264.en.srt")
	if err := os.WriteFile(video, []byte("dummy-video-bytes"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(existingSub, []byte("keep-original-subtitle"), 0o600); err != nil {
		t.Fatal(err)
	}

	// Dry-run parity live: babelfish invalid languages, bad sed regex, and bad config values fail with exit 2.
	r.fail(t, false, client.CodeInvalidLanguage, 2, "download", "--dry-run", "-l", "zz", "-d", outDir, "--cache-dir", r.cacheDir, video)
	r.fail(t, false, client.CodeInvalidLanguage, 2, "download", "--dry-run", "-l", "en-ZZ", "-d", outDir, "--cache-dir", r.cacheDir, video)
	r.fail(t, false, client.CodeInvalidLanguage, 2, "download", "--dry-run", "-l", "sr-Latn-RS", "-d", outDir, "--cache-dir", r.cacheDir, video)
	r.fail(t, false, "USAGE_INVALID", 2, "download", "--dry-run", "-l", "en", "--name", "s/(/x/", "-d", outDir, "--cache-dir", r.cacheDir, video)

	badCfgAge := filepath.Join(r.dir, "bad-age.toml")
	if err := os.WriteFile(badCfgAge, []byte("[download]\nage = \"99z\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	r.fail(t, false, client.CodeConfigInvalid, 2, "download", "--dry-run", "--config", badCfgAge, "-l", "en", "-d", outDir, "--cache-dir", r.cacheDir, video)

	badCfgFmt := filepath.Join(r.dir, "bad-fmt.toml")
	if err := os.WriteFile(badCfgFmt, []byte("[download]\nsubtitle_format = \"bogus\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	r.fail(t, false, client.CodeConfigInvalid, 2, "download", "--dry-run", "--config", badCfgFmt, "-l", "en", "-d", outDir, "--cache-dir", r.cacheDir, video)

	// Config [download] force = true without CLI --force requires confirmation (exit 2) and leaves subtitle intact.
	forceCfg := filepath.Join(r.dir, "force.toml")
	if err := os.WriteFile(forceCfg, []byte("[download]\nforce = true\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	r.fail(t, false, "CONFIRMATION_REQUIRED", 2, "download", "--config", forceCfg, "-l", "en", "-P", "ALL", "-R", "ALL", "-d", outDir, "--cache-dir", r.cacheDir, video)

	// SUBLIMINAL_DOWNLOAD_FORCE=1 env var is scrubbed so repeat stays idempotent and keeps existing subtitle.
	out, errOut, exit := r.invokeEnv(t, false, []string{"SUBLIMINAL_DOWNLOAD_FORCE=1"},
		"subliminal", "download", "-l", "en", "-P", "ALL", "-R", "ALL", "-d", outDir, "--cache-dir", r.cacheDir, video)
	if exit != 0 {
		t.Fatalf("download with scrubbed env exited %d: stdout=%s stderr=%s", exit, out, errOut)
	}
	assertManifestSchema(t, "subliminal download", false, out)
	envRes := liveDecode[struct {
		Ignored    int `json:"ignored"`
		Downloaded int `json:"downloaded"`
	}](t, out)
	if envRes.Ignored != 1 || envRes.Downloaded != 0 {
		t.Fatalf("expected scrubbed env to keep existing subtitle ignored, got %+v", envRes)
	}

	// Apostrophe filename ignored repeat parses cleanly and matches manifest schema (no null arrays).
	aposVid := filepath.Join(vidDir, "It's.Always.Sunny.in.Philadelphia.S01E01.mkv")
	aposSub := filepath.Join(outDir, "It's.Always.Sunny.in.Philadelphia.S01E01.en.srt")
	if err := os.WriteFile(aposVid, []byte("vid"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(aposSub, []byte("existing"), 0o600); err != nil {
		t.Fatal(err)
	}
	aposOut := r.ok(t, "download", "-l", "en", "-P", "ALL", "-R", "ALL", "-d", outDir, "--cache-dir", r.cacheDir, aposVid)
	assertManifestSchema(t, "subliminal download", false, aposOut)
	aposRes := liveDecode[struct {
		Ignored int `json:"ignored"`
	}](t, aposOut)
	if aposRes.Ignored != 1 {
		t.Fatalf("expected apostrophe video ignored=1, got %+v", aposRes)
	}

	// Conditional metadata backends: ffprobe when installed, mkvmerge prereq check when missing.
	if _, err := exec.LookPath("ffprobe"); err == nil {
		ffOut := r.ok(t, "download", "-l", "en", "-P", "ALL", "-r", "metadata", "--metadata-provider", "ffmpeg", "-d", outDir, "--cache-dir", r.cacheDir, video)
		assertManifestSchema(t, "subliminal download", false, ffOut)
	} else {
		r.fail(t, false, "PREREQ_MISSING", 78, "download", "-l", "en", "-P", "ALL", "-r", "metadata", "--metadata-provider", "ffmpeg", "-d", outDir, "--cache-dir", r.cacheDir, video)
	}
	if _, err := exec.LookPath("mkvmerge"); err == nil {
		mkvOut := r.ok(t, "download", "-l", "en", "-P", "ALL", "-r", "metadata", "--metadata-provider", "mkvmerge", "-d", outDir, "--cache-dir", r.cacheDir, video)
		assertManifestSchema(t, "subliminal download", false, mkvOut)
	} else {
		r.fail(t, false, "PREREQ_MISSING", 78, "download", "-l", "en", "-P", "ALL", "-r", "metadata", "--metadata-provider", "mkvmerge", "-d", outDir, "--cache-dir", r.cacheDir, video)
	}
}
