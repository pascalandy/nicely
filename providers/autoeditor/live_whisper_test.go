package autoeditor

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/pascalandy/nicely/providers/autoeditor/client"
)

func liveWhisperModel(t *testing.T) string {
	t.Helper()
	candidates := []string{
		os.Getenv("NCLY_WHISPER_MODEL"),
		filepath.Join(os.TempDir(), "models", "ggml-tiny.en-q5_1.bin"),
	}
	for _, path := range candidates {
		if path == "" {
			continue
		}
		if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() {
			return path
		}
	}
	t.Fatal("local ggml Whisper test model not found; set NCLY_WHISPER_MODEL")
	return ""
}

func TestLiveWhisperJobs(t *testing.T) {
	r := newLiveRun(t)
	clip := r.sampleClip(t, "whisper_src.mp4", "")
	model := liveWhisperModel(t)

	// whisper-default: usage call with no flags.
	def := liveDecode[client.WhisperResult](t, r.autoeditor(t, "whisper", "transcribe", clip, model))
	liveEqual(t, def.Format, "text")
	liveEqual(t, def.Input, clip)
	liveEqual(t, def.Model, model)

	// whisper-transcribe: all row flags in one call.
	tr := liveDecode[client.WhisperResult](t, r.autoeditor(t,
		"whisper", "transcribe", clip, model,
		"--format", "json",
		"--language", "en",
		"--split-words",
		"--translate",
		"--queue", "10",
		"--prompt", "test",
		"--threads", "2",
		"--threshold", "0.1",
		"--debug",
	))
	liveEqual(t, tr.Format, "json")
	if tr.Text == "" || len(tr.Cues) == 0 {
		t.Fatalf("expected non-empty whisper JSON cues: %#v", tr)
	}

	// whisper-write: all row flags in one call, dry-run, and overwrite confirmation.
	outSRT := r.path("transcript.srt")
	dry := liveDecode[struct {
		DryRun               bool   `json:"dry_run"`
		Output               string `json:"output"`
		ConfirmationRequired bool   `json:"confirmation_required"`
	}](t, r.autoeditor(t,
		"whisper", "write", clip, model, outSRT,
		"--format", "srt",
		"--language", "en",
		"--threads", "2",
		"--dry-run",
	))
	liveEqual(t, dry.DryRun, true)
	liveEqual(t, dry.Output, outSRT)
	liveEqual(t, dry.ConfirmationRequired, false)
	if _, err := os.Stat(outSRT); !os.IsNotExist(err) {
		t.Fatalf("dry-run created transcript: %v", err)
	}

	wr := liveDecode[client.WhisperWriteResult](t, r.autoeditor(t,
		"whisper", "write", clip, model, outSRT,
		"--format", "srt",
		"--language", "en",
		"--threads", "2",
		"--split-words",
		"--prompt", "test",
	))
	liveEqual(t, wr.Output, outSRT)
	liveEqual(t, wr.Format, "srt")
	if info, err := os.Stat(outSRT); err != nil || info.Size() == 0 {
		t.Fatalf("expected non-empty SRT file: %v", err)
	}

	r.fail(t, "CONFIRMATION_REQUIRED", 2,
		"whisper", "write", clip, model, outSRT,
		"--format", "srt", "--language", "en", "--threads", "2",
	)
	r.autoeditor(t,
		"whisper", "write", clip, model, outSRT,
		"--format", "srt", "--language", "en", "--threads", "2", "--force",
	)

	badModel := r.path("bad_model.bin")
	if err := os.WriteFile(badModel, []byte("not a ggml model"), 0o600); err != nil {
		t.Fatal(err)
	}
	r.fail(t, client.CodeWhisperModelFailed, 2, "whisper", "transcribe", clip, badModel)
}
