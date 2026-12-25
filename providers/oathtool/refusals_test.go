package oathtool

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/providers/oathtool/client"
	"github.com/pascalandy/nicely/sdk/contract"
)

func TestRefusals(t *testing.T) {
	key := write(t, rfcHex)
	dir := filepath.Dir(key)
	if os.Geteuid() == 0 {
		t.Fatal("run this test as a user without root rights")
	}
	locked := write(t, rfcHex)
	if err := os.Chmod(locked, 0); err != nil {
		t.Fatal(err)
	}
	usage, failed := contract.ExitUsage, contract.ExitRuntime
	const never, code = "echo 755224", "755224"
	type flags = map[string]string
	for _, tc := range []struct {
		name, path, key, code, body string
		flags                       flags
		want                        contract.Code
		exit                        contract.ExitCode
	}{
		{"missing file", "totp generate", key + ".none", "", never, nil, client.CodeFileNotFound, usage},
		{"missing parent", "hotp generate", dir + "/none/../key.txt", "", never, nil, client.CodeFileNotFound, usage},
		{"locked file", "hotp check", locked, code, never, nil, client.CodePermissionDenied, usage},
		{"folder", "hotp generate", dir, "", never, nil, contract.UsageInvalid, usage},
		{"empty file", "hotp generate", write(t, ""), "", never, nil, client.CodeInvalidKey, usage},
		{"blank line", "hotp generate", write(t, "\n"), "", never, nil, client.CodeInvalidKey, usage},
		{"blank first line", "totp check", write(t, "\n3132\n"), code, never, nil, client.CodeInvalidKey, usage},
		{"spaces", "totp generate", write(t, "  \n"), "", never, flags{"base32": "true"}, client.CodeInvalidKey, usage},
		{"NUL byte", "hotp generate", write(t, "3132\x0033\n"), "", never, nil, client.CodeInvalidKey, usage},
		{"NUL byte at the start", "totp check", write(t, "\x003132\n"), code, never, flags{"base32": "true"}, client.CodeInvalidKey, usage},
		{"two keys", "hotp generate", write(t, "3132\n3334\n"), "", never, nil, client.CodeInvalidKey, usage},
		{"large file", "hotp generate", write(t, strings.Repeat("3", 64_001)), "", never, nil, client.CodeInvalidKey, usage},
		{"bad hex", "hotp generate", key, "", "echo 'oathtool: hex decoding of secret key failed' >&2; exit 1", nil, client.CodeInvalidKey, usage},
		{"bad base32", "totp check", key, code, "echo 'oathtool: base32 decoding failed: Base32 string is invalid' >&2; exit 1", nil, client.CodeInvalidKey, usage},
		{"hotp without a match", "hotp check", key, code, "echo 'oathtool: password \"755224\" not found in range 0 .. 0' >&2; exit 2", nil, client.CodeNoMatch, usage},
		{"totp without a match", "totp check", key, code, "echo 'oathtool: password \"755224\" not found in range 1 .. 1' >&2; exit 2", nil, client.CodeNoMatch, usage},
		{"short code", "hotp check", key, "12345", never, nil, contract.UsageInvalid, usage},
		{"long code", "totp check", key, "123456789", never, nil, contract.UsageInvalid, usage},
		{"code from stdin", "hotp check", key, "-", never, nil, contract.UsageInvalid, usage},
		{"code with letters", "hotp check", key, "75522x", never, nil, contract.UsageInvalid, usage},
		{"negative counter", "hotp generate", key, "", never, flags{"counter": "-1"}, contract.UsageInvalid, usage},
		{"large counter", "hotp check", key, code, never, flags{"counter": "9007199254740992"}, contract.UsageInvalid, usage},
		{"counters over the limit", "hotp generate", key, "", never, flags{"counter": "9007199254740991", "count": "2"}, contract.UsageInvalid, usage},
		{"window over the limit", "hotp check", key, code, never, flags{"counter": "9007199254740990", "window": "5"}, contract.UsageInvalid, usage},
		{"no counter after the check", "hotp check", key, code, never, flags{"counter": "9007199254740991"}, contract.UsageInvalid, usage},
		{"no code", "hotp generate", key, "", never, flags{"count": "0"}, contract.UsageInvalid, usage},
		{"too many codes", "totp generate", key, "", never, flags{"count": "1001"}, contract.UsageInvalid, usage},
		{"digits", "hotp generate", key, "", never, flags{"digits": "9"}, contract.UsageInvalid, usage},
		{"negative window", "hotp check", key, code, never, flags{"window": "-1"}, contract.UsageInvalid, usage},
		{"large window", "totp check", key, code, never, flags{"window": "1000001"}, contract.UsageInvalid, usage},
		{"window before the start", "totp check", key, code, never, flags{"now": "@59", "window": "2"}, contract.UsageInvalid, usage},
		{"algorithm", "totp generate", key, "", never, flags{"algorithm": "md5"}, contract.UsageInvalid, usage},
		{"free text time", "totp generate", key, "", never, flags{"now": "tomorrow"}, contract.UsageInvalid, usage},
		{"negative time", "totp generate", key, "", never, flags{"now": "@-5"}, contract.UsageInvalid, usage},
		{"empty time", "totp generate", key, "", never, flags{"now": ""}, contract.UsageInvalid, usage},
		{"empty start time", "totp check", key, code, never, flags{"start-time": ""}, contract.UsageInvalid, usage},
		{"time after 9999", "totp generate", key, "", never, flags{"now": "@253402300800"}, contract.UsageInvalid, usage},
		{"start time", "totp check", key, code, never, flags{"start-time": "2026-01-31"}, contract.UsageInvalid, usage},
		{"time before the start", "totp generate", key, "", never, flags{"now": "@10", "start-time": "@11"}, contract.UsageInvalid, usage},
		{"zero step", "totp generate", key, "", never, flags{"step": "0"}, contract.UsageInvalid, usage},
		{"step over a day", "totp check", key, code, never, flags{"step": "86401"}, contract.UsageInvalid, usage},
		{"unmatched failure", "hotp generate", key, "", "echo odd >&2; exit 1", nil, contract.Runtime, failed},
		{"known text with another exit", "hotp check", key, code, "echo 'not found in range' >&2; exit 1", nil, contract.Runtime, failed},
		{"no output", "hotp generate", key, "", ":", nil, contract.Runtime, failed},
		{"cut code", "hotp generate", key, "", "echo 75522", nil, contract.Runtime, failed},
		{"text for a code", "totp generate", key, "", "echo 75522x", nil, contract.Runtime, failed},
		{"missing codes", "totp generate", key, "", never, flags{"count": "2"}, contract.Runtime, failed},
		{"no distance", "hotp check", key, code, ":", nil, contract.Runtime, failed},
		{"distance over the window", "totp check", key, code, "echo 1", nil, contract.Runtime, failed},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fake(t, "2.6.15", tc.body)
			want := contract.Verdict{Lead: tc.want, Exit: tc.exit}
			if v := registry(t).Decide(run(t, tc.path, []string{tc.key, tc.code}, tc.flags)); v != want {
				t.Fatalf("got %+v", v)
			}
		})
	}
}
