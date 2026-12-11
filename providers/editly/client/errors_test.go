package client

import (
	"errors"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
)

func assertCode(t *testing.T, err error, want string) {
	t.Helper()
	if want == "" {
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		return
	}
	var coded interface{ Code() string }
	if !errors.As(err, &coded) || coded.Code() != want {
		t.Fatalf("got %T (%v), want code %s", err, err, want)
	}
}

func TestMapExitStderrPatterns(t *testing.T) {
	cases := []struct {
		name   string
		exit   int
		stdout string
		stderr string
		want   string
	}{
		{"clean exit", 0, "", "", ""},
		{"display unavailable", 1, "", "Caught error Error: gl returned null, this probably means that some dependencies are not installed. See README.\n    at default", CodeDisplayUnavailable},
		{"remote blocked", 1, "", "Caught error AssertionError [ERR_ASSERTION]: Remote requests are not allowed\n", CodeRemoteRequestsDenied},
		{"bad transition", 1, "", "Fontconfig warning: foo\nCaught error TypeError: Cannot read properties of undefined (reading 'glsl')\n", CodeInvalidTransition},
		{"missing transition name", 1, "", "Caught error AssertionError [ERR_ASSERTION]: Please specify transition name or set duration to 0\n", CodeInvalidTransition},
		{"corrupt clip", 2, "Usage\n", "Invalid file for clip fake.mp4\n", CodeInvalidClip},
		{"unrecognized clip", 1, "", "Caught error Error: Unrecognized clip or file type \"bad.bin\"\n", CodeInvalidClip},
		{"missing file enoent", 1, "", "Caught error Error: ENOENT: no such file or directory, open 'missing.mp4'\n", CodeFileNotFound},
		{"missing file assert", 1, "", "Caught error AssertionError [ERR_ASSERTION]: File does not exist missing.png\n", CodeFileNotFound},
		{"bad json5 syntax", 1, "", "Caught error SyntaxError: JSON5: invalid character 'j' at 1:10\n", CodeInvalidSpec},
		{"canvas func error", 1, "", "Caught error AssertionError [ERR_ASSERTION]: \"func\" must be a function\n", CodeInvalidSpec},
		{"invalid layer type", 1, "", "Caught error Error: Invalid layer type bogus\n", CodeInvalidSpec},
		{"missing clips length", 1, "", "Caught error TypeError: Cannot read properties of undefined (reading 'length')\n", CodeInvalidSpec},
		{"empty clips assert", 1, "", "Caught error AssertionError [ERR_ASSERTION]: Please provide at least 1 clip\n", CodeInvalidSpec},
		{"missing text assert", 1, "", "Caught error AssertionError [ERR_ASSERTION]: Please specify a text\n", CodeInvalidSpec},
		{"transition object assert", 1, "", "Caught error AssertionError [ERR_ASSERTION]: Transition must be an object\n", CodeInvalidSpec},
		{"cut range assert", 1, "", "Caught error AssertionError [ERR_ASSERTION]: cutFrom must be lower than cutTo\n", CodeInvalidSpec},
		{"start stop assert", 1, "", "Caught error AssertionError [ERR_ASSERTION]: Invalid start 5 or stop 2 (1)\n", CodeInvalidSpec},
		{"meow usage help", 2, "  Usage\n    $ editly CLIP1\n", "", string(contract.Runtime)},
		{"unknown ffmpeg error", 1, "", "Command failed with EPIPE: ffmpeg\n", string(contract.Runtime)},
		{"unknown exit code", 75, "", "transient looking message\n", string(contract.Runtime)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := mapExit(rawResult{exit: tc.exit, stdout: []byte(tc.stdout), stderr: []byte(tc.stderr)})
			assertCode(t, err, tc.want)
		})
	}
}

func TestMapExitExtractsPathAndDiagnostics(t *testing.T) {
	enoent := mapExit(rawResult{exit: 1, stderr: []byte("Caught error Error: ENOENT: no such file or directory, open 'sub/missing.mp4'\n")})
	var missing *FileNotFoundError
	if !errors.As(enoent, &missing) || missing.Path != "sub/missing.mp4" {
		t.Fatalf("ENOENT path = %#v, want sub/missing.mp4", missing)
	}

	notExist := mapExit(rawResult{exit: 1, stderr: []byte("Caught error AssertionError [ERR_ASSERTION]: File does not exist nope.png\n")})
	missing = nil
	if !errors.As(notExist, &missing) || missing.Path != "nope.png" {
		t.Fatalf("File does not exist path = %#v, want nope.png", missing)
	}

	noisy := mapExit(rawResult{
		exit:   1,
		stderr: []byte("Fontconfig warning: foo\nWARNING: ffmpeg: Unknown version string\n    at internal\nCommand failed with EPIPE: ffmpeg\n"),
	})
	var rtErr *RuntimeError
	if !errors.As(noisy, &rtErr) || rtErr.DetailText != "Command failed with EPIPE: ffmpeg" {
		t.Fatalf("RuntimeError detail = %#v", rtErr)
	}
}

func TestParseSummaryDetectsDriftedOutput(t *testing.T) {
	good := []byte("250x250 15fps\n  0% 100% Done\n\nDone. Output file can be found at:\nout.mp4\n")
	summary, err := parseSummary(good, true)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if summary.width != 250 || summary.height != 250 || summary.fps != 15 || len(summary.verbose) == 0 {
		t.Fatalf("unexpected summary: %#v", summary)
	}
	for _, tc := range []struct{ name, out string }{
		{"empty stdout", ""},
		{"missing done marker", "250x250 15fps\n"},
		{"missing dims", "Done. Output file can be found at:\nout.mp4\n"},
		{"zero dims", "0x250 15fps\nDone. Output file can be found at:\nout.mp4\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := parseSummary([]byte(tc.out), false)
			assertCode(t, err, string(contract.Runtime))
		})
	}
}
