package client

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
)

func TestValidators(t *testing.T) {
	cases := []struct {
		name  string
		field string
		err   error
	}{
		{"unknown bits", "bits", ValidateBits(48)},
		{"supported legacy bits", "", ValidateBits(40)},
		{"high compression level", "compression-level", ValidateCompressionLevel(10)},
		{"low compression level", "compression-level", ValidateCompressionLevel(0)},
		{"max compression level", "", ValidateCompressionLevel(9)},
		{"low JPEG quality", "jpeg-quality", ValidateJPEGQuality(-1)},
		{"high JPEG quality", "jpeg-quality", ValidateJPEGQuality(101)},
		{"min JPEG quality", "", ValidateJPEGQuality(0)},
		{"max JPEG quality", "", ValidateJPEGQuality(100)},
		{"object streams", "object-streams", ValidateObjectStreams("disabled")},
		{"stream data", "stream-data", ValidateStreamData("inflate")},
		{"decode level", "decode-level", ValidateDecodeLevel("every")},
		{"flatten annotations", "flatten-annotations", ValidateFlattenAnnotations("all,print")},
		{"remove unreferenced", "remove-unreferenced-resources", ValidateRemoveUnref("y")},
		{"JSON export file", "json-stream-data", ValidateJSONStreamData("file", false)},
		{"JSON write file", "", ValidateJSONStreamData("file", true)},
		{"invalid JSON stream", "json-stream-data", ValidateJSONStreamData("binary", true)},
		{"invalid angle", "rotate", ValidateRotateSpec("45")},
		{"missing range", "rotate", ValidateRotateSpec("90:")},
		{"signed rotation", "", ValidateRotateSpec("-270:1-z:even")},
		{"invalid yes or no", "keep-files-open", ValidateYN("keep-files-open", "yes")},
		{"optional yes or no", "", ValidateYN("keep-files-open", "")},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if tc.field == "" {
				assertCode(t, tc.err, "")
				return
			}
			var usage *UsageError
			if !errors.As(tc.err, &usage) || usage.Field() != tc.field || usage.HintKey == "" || len(usage.HintData) == 0 {
				t.Fatalf("expected a bounded usage error for %s, got %v", tc.field, tc.err)
			}
		})
	}
}

func TestCommonArguments(t *testing.T) {
	zero, negative := 0, -1
	_, err := BuildGlobalArgs(&GlobalLimits{ParserMaxErrors: &negative})
	assertCode(t, err, string(contract.UsageInvalid))
	_, err = BuildCommonArgs(CommonOpts{KeepFilesOpenThreshold: &negative})
	assertCode(t, err, string(contract.UsageInvalid))
	_, err = BuildCommonArgs(CommonOpts{PasswordMode: "utf16"})
	assertCode(t, err, string(contract.UsageInvalid))

	args, err := BuildCommonArgs(CommonOpts{
		Global: &GlobalLimits{ParserMaxErrors: &zero}, PasswordMode: "hex-bytes",
		PasswordAsHex: true, KeepFilesOpenThreshold: &zero, WarningExit0: true,
	})
	assertCode(t, err, "")
	want := []string{
		"--global", "--parser-max-errors=0", "--", "--keep-files-open-threshold=0",
		"--password-mode=hex-bytes", "--password-is-hex-key", "--warning-exit-0",
	}
	if !slices.Equal(args, want) {
		t.Fatalf("args = %q, want %q", args, want)
	}
}

func TestReadPasswordFileBoundsFirstLine(t *testing.T) {
	dir := t.TempDir()
	large := strings.Repeat("x", 64*1024+1)
	path := stubFixture(t, dir, "oversized-first-line", large+"\n")
	_, err := ReadPasswordFile(path)
	assertCode(t, err, string(contract.UsageInvalid))

	path = stubFixture(t, dir, "short-first-line", "test password\r\n"+large)
	got, err := ReadPasswordFile(path)
	if err != nil || got != "test password" {
		t.Fatalf("failed to read the first line: %v", err)
	}
}
