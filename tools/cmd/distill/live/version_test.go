package live

import "testing"

func TestVersionProbe(t *testing.T) {
	for manifest, want := range map[string]string{
		"[programs.flac]\nversion = '1'":                       "--version",
		"[programs.flac]\nprobe = ['-V']":                      "-V",
		"[programs.flac]\nprobe = ['version']":                 "version",
		"[programs.other]\nversion = '1'":                      "",
		"[programs.flac]\nprobe = []":                          "",
		"[programs.flac]\nprobe = ['-c', 'echo 1.5.0']":        "",
		"[programs.flac]\nprobe = ['--version', '--output=x']": "",
		"[programs.flac]\nprobe = ['--help']":                  "",
		"programs = 1":                                         "",
	} {
		got, err := probeOf([]byte(manifest), "flac")
		if got != want || (err == nil) != (want != "") {
			t.Errorf("%q: got %q, %v", manifest, got, err)
		}
	}
	for text, want := range map[string]string{
		"qpdf version 12.4.2\nRun qpdf --copyright": "12.4.2",
		"flac 1.5.0": "1.5.0",
		"LAME 64bits version 4.0 (https://lame.sourceforge.io)": "4.0",
		"speexenc (Speex encoder) version 1.2.1 (compiled Oct)": "1.2.1",
		"tool (1.2.3)":                            "1.2.3",
		"tool version 12.4.2-rc1":                 "12.4.2-rc1",
		"ffmpeg version 6.1.1-3ubuntu5 Copyright": "6.1.1-3ubuntu5",
		"tool 7 from 2026":                        "",
		"release 3. next":                         "",
	} {
		if got := versionIn(text); got != want {
			t.Errorf("%q: got %q, want %q", text, got, want)
		}
	}
}
