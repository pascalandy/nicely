package sox

import (
	"testing"

	"github.com/pascalandy/nicely/providers/sox/client"
	"github.com/pascalandy/nicely/sdk/contract"
)

func TestToolRefusals(t *testing.T) {
	// The script acts on the run that writes, not on the decoding or the header.
	const work = `case "$all" in --i*|*' -t s32 '*) ;; *) `
	failed := contract.Verdict{Lead: contract.Runtime, Exit: contract.ExitRuntime}
	for name, tc := range map[string]struct {
		script string
		want   contract.Verdict
	}{
		"effect":        {`echo 'sox FAIL bass: cannot parse gain' >&2; exit 1`, usage(client.CodeEffectInvalid)},
		"option":        {`echo 'sox FAIL util: -w: Nope' >&2; exit 1`, usage(client.CodeEffectInvalid)},
		"position":      {`echo 'sox WARN trim: Start position is after expected end of audio.' >&2; exit 0`, usage(client.CodeEffectInvalid)},
		"not reached":   {`echo 'sox WARN trim: last 1 position(s) not reached.' >&2; exit 0`, usage(client.CodeEffectInvalid)},
		"output":        {`echo "sox FAIL formats: can't open output file x: compression level" >&2; exit 2`, usage(contract.UsageInvalid)},
		"other bits":    {`echo "sox WARN formats: wav can't encode to 16-bit" >&2`, usage(contract.UsageInvalid)},
		"unknown":       {`echo 'sox FAIL sox: out of luck' >&2; exit 2`, failed},
		"quiet failure": {`exit 2`, failed},
		"no file":       {`exit 0`, failed},
	} {
		t.Run(name, func(t *testing.T) {
			tool(t, work+tc.script+`;; esac`)
			dir := inputs(t)
			refuses(t, newCall(t, "effect", flags{"force": "true", "bits": "16"}, lists{"effect": {"bass 3"}}, "tone.wav", "old.wav"), tc.want, dir)
		})
	}
	for name, script := range map[string]string{
		"cut result":  `case "$all" in *'/f2.wav -t s32'*) printf '\0\0\0\100'; exit 0;; esac`,
		"half length": `case "$all" in *'/f2.wav -t s32'*) printf '\0\0\0\100'; exit 0;; --i*f2.wav) printf 'Channels: 1\nSample Rate: 8000\nDuration: 0 = 1 samples ~\nSample Encoding: PCM\n'; exit 0;; esac`,
		"odd header":  `case "$all" in --i*f2.wav) echo odd; exit 0;; esac`,
		"odd count":   `case "$all" in --i*f2.wav) printf 'Channels: 1\nSample Rate: 8000\nDuration: odd\nSample Encoding: x\n'; exit 0;; esac`,
		"bad results": `case "$all" in *'/f2.wav -t s32'*) echo 'sox FAIL wav: odd' >&2; printf '\0\0\0\100'; exit 0;; esac`,
	} {
		t.Run(name, func(t *testing.T) {
			tool(t, script)
			dir := inputs(t)
			refuses(t, newCall(t, "convert", flags{"force": "true"}, nil, "tone.wav", "old.wav"), failed, dir)
		})
	}
	tool(t, work+`echo odd; exit 0;; esac`)
	dir := inputs(t)
	for verb, args := range map[string][]string{"stats": {"tone.wav"}, "list": {"effects"}, "noise profile": {"tone.wav", "x"}, "spectrogram": {"tone.wav", "x"}} {
		refuses(t, newCall(t, verb, nil, nil, args...), failed, dir)
	}
	refuses(t, newCall(t, "plot", flags{"effect": "bass 3"}, nil, "x"), usage(client.CodeEffectInvalid), withPlot(t, dir))
}

// withPlot makes a fake whose effect has no plot.
func withPlot(t *testing.T, dir string) string {
	t.Helper()
	tool(t, `case "$all" in *--plot*) exit 0;; esac`)
	return dir
}

// TestOtherLayout gives a result whose rate or channels are not those that sox announced.
func TestOtherLayout(t *testing.T) {
	for _, result := range []string{"fast", "stereo"} {
		tool(t, "")
		dir := inputs(t)
		t.Setenv("RESULT", result)
		refuses(t, newCall(t, "convert", nil, nil, "tone.wav", "x.wav"), usage(contract.UsageInvalid), dir)
	}
}

func TestDevice(t *testing.T) {
	want := contract.Verdict{Lead: client.CodeDeviceUnavailable, Exit: contract.ExitHuman}
	for _, script := range []string{
		`case "$all" in *' hw:9'*) echo "sox FAIL formats: can't open output file hw:9: busy" >&2; exit 2;; esac`,
		`case "$all" in *' hw:9'*) exit 141;; esac`,
	} {
		tool(t, script)
		dir := inputs(t)
		before := names(t, dir)
		for verb, args := range map[string][]string{"play": {"tone.wav"}, "record": {"x.wav"}} {
			f := flags{"device": "hw:9"}
			if verb == "record" {
				f["seconds"] = "1"
			}
			if v, _ := run(t, newCall(t, verb, f, nil, args...)); v != want || names(t, dir) != before {
				t.Errorf("%s: %+v %s", verb, v, names(t, dir))
			}
		}
	}
}
