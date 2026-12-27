package ffmpeg

import (
	"os"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func diagnosticCall(t *testing.T, message string) providertest.FileCase {
	bin, dir := t.TempDir(), t.TempDir()
	script := `#!/bin/sh
if [ "$1" = -version ]; then echo 'ffmpeg version 9.1'; exit 0; fi
printf '%s\n' '` + strings.ReplaceAll(message, "'", "'\\''") + `' >&2
exit 234
`
	if err := os.WriteFile(bin+"/ffmpeg", []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	writeSample(t, dir+"/in.mp4")
	return providertest.FileCase{Call: testCall(t, "verify", dir+"/in.mp4"), Protected: []string{dir}}
}

func TestDiagnosticGuard(t *testing.T) {
	providertest.Diagnostic(t, Provider, "ffmpeg verify", providertest.ToolError{
		Message: "[in#0 @ 0x1] Unknown input format: 'nope'",
		Want:    contract.Verdict{Lead: "FFMPEG_FORMAT_NOT_FOUND", Exit: 2},
	}, diagnosticCall)
	providertest.Diagnostic(t, Provider, "ffmpeg verify", providertest.ToolError{
		Message: "[error] Error opening input files: Invalid data found when processing input",
		Want:    contract.Verdict{Lead: "FFMPEG_INVALID_MEDIA", Exit: 2},
	}, diagnosticCall)
}
