package client

import (
	"slices"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
)

func TestOptionValidators(t *testing.T) {
	negInt := -1
	highCRF := 64
	zeroScale := 0.0
	badThresh := 1.5
	zeroInt := 0
	usage := string(contract.UsageInvalid)

	_, err := BuildEditArgs(EditOpts{Progress: "bogus"})
	assertCode(t, err, usage)
	_, err = BuildEditArgs(EditOpts{Resolution: "bad"})
	assertCode(t, err, usage)
	_, err = BuildEditArgs(EditOpts{Transition: "dissolve"})
	assertCode(t, err, usage)
	_, err = BuildEditArgs(EditOpts{SampleRate: "44.1"})
	assertCode(t, err, usage)
	_, err = BuildEditArgs(EditOpts{SampleRate: "48k"})
	assertCode(t, err, usage)
	_, err = BuildEditArgs(EditOpts{SampleRate: "48khz"})
	assertCode(t, err, usage)
	_, err = BuildEditArgs(EditOpts{SampleRate: "abc"})
	assertCode(t, err, usage)
	_, err = BuildEditArgs(EditOpts{SampleRate: "1e5"})
	assertCode(t, err, usage)
	_, err = BuildEditArgs(EditOpts{FrameRate: "inf/1"})
	assertCode(t, err, usage)
	_, err = BuildEditArgs(EditOpts{FrameRate: "1/inf"})
	assertCode(t, err, usage)
	_, err = BuildEditArgs(EditOpts{FrameRate: "nan/1"})
	assertCode(t, err, usage)
	_, err = BuildEditArgs(EditOpts{Marker: []string{"1s,Intro,bogus"}})
	assertCode(t, err, usage)
	_, err = BuildEditArgs(EditOpts{Margin: "--foo"})
	assertCode(t, err, usage)
	_, err = BuildEditArgs(EditOpts{EditLevel: []string{"1:audio"}})
	assertCode(t, err, usage)
	_, err = BuildEditArgs(EditOpts{WhenLevel: []string{"2:--bad"}})
	assertCode(t, err, usage)

	_, err = BuildRenderArgs(RenderOpts{CRF: &highCRF})
	assertCode(t, err, usage)
	_, err = BuildRenderArgs(RenderOpts{GOP: &negInt})
	assertCode(t, err, usage)
	_, err = BuildRenderArgs(RenderOpts{Scale: &zeroScale})
	assertCode(t, err, usage)
	_, err = BuildRenderArgs(RenderOpts{AudioNormalize: "bogus"})
	assertCode(t, err, usage)
	_, err = BuildRenderArgs(RenderOpts{Faststart: true, NoFaststart: true})
	assertCode(t, err, usage)
	_, err = BuildRenderArgs(RenderOpts{VideoCodec: "--bad"})
	assertCode(t, err, usage)

	_, _, err = BuildExportSpec(ExportOpts{Format: "bogus"})
	assertCode(t, err, usage)
	_, _, err = BuildExportSpec(ExportOpts{Format: "premiere", Attrs: []string{"bad"}})
	assertCode(t, err, usage)
	_, _, err = BuildExportSpec(ExportOpts{Format: "premiere", Attrs: []string{"name=A,B"}})
	assertCode(t, err, usage)

	_, err = BuildLevelsArgs(LevelsOpts{Display: "bogus"})
	assertCode(t, err, usage)
	_, err = BuildLevelsArgs(LevelsOpts{Timebase: "0"})
	assertCode(t, err, usage)
	_, err = BuildLevelsArgs(LevelsOpts{Timebase: "ntsc"})
	assertCode(t, err, usage)
	_, err = BuildLevelsArgs(LevelsOpts{Timebase: "inf/1"})
	assertCode(t, err, usage)

	_, err = BuildWhisperArgs(WhisperOpts{Threads: &zeroInt})
	assertCode(t, err, usage)
	_, err = BuildWhisperArgs(WhisperOpts{Threshold: &badThresh})
	assertCode(t, err, usage)
	_, err = BuildWhisperArgs(WhisperOpts{Prompt: "--bad"})
	assertCode(t, err, usage)

	assertCode(t, ValidateURL("file:///etc/passwd"), usage)
	assertCode(t, ValidateDownloadTemplate("../escape.mp4"), usage)
}

func TestValidNamedFrameRatesSampleRatesAndTiers(t *testing.T) {
	for _, rate := range []string{"ntsc", "film", "pal", "ntsc_film", "29.97", "30000/1001"} {
		if _, err := BuildEditArgs(EditOpts{FrameRate: rate}); err != nil {
			t.Fatalf("FrameRate %q rejected: %v", rate, err)
		}
	}
	for _, sr := range []string{"44100", "48000Hz", "44.1kHz"} {
		if _, err := BuildEditArgs(EditOpts{SampleRate: sr}); err != nil {
			t.Fatalf("SampleRate %q rejected: %v", sr, err)
		}
	}
	args, err := BuildEditArgs(EditOpts{
		Margin:    "-0.1s",
		EditLevel: []string{"2:audio:-12dB"},
		WhenLevel: []string{"2:speed:1.5"},
		Marker:    []string{"1s,Intro,Blue,hello"},
	})
	if err != nil {
		t.Fatalf("valid tiered edit args rejected: %v", err)
	}
	for _, want := range []string{"--edit:2", "audio:-12dB", "--when:2", "speed:1.5", "-0.1s"} {
		if !slices.Contains(args, want) {
			t.Fatalf("missing %q in %v", want, args)
		}
	}
	if !IsExportExt(".v3") || !IsExportExt(".XML") || IsExportExt(".mp4") {
		t.Fatal("IsExportExt mismatch")
	}
}
