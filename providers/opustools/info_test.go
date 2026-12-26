package opustools

import (
	"testing"

	"github.com/pascalandy/nicely/providers/opustools/client"
	"github.com/pascalandy/nicely/sdk/contract"
)

func TestInfo(t *testing.T) {
	fakeTools(t, "")
	v, got := run(t, newCall(t, "info", nil, "testdata/tone.opus"))
	if v.Exit != 0 {
		t.Fatalf("%+v", v)
	}
	check(t, got, fields{"valid": true, "warning_count": 0, "error_count": 0, "stream_count": 1, "seconds": 0.1, "channels": 1, "comments": 3})
	fakeTools(t, `[ -z "$quiet" ] || { printf 'Processing file "%s"...\n\nWARNING: one\nmore\n\tERROR: two\n' "$last"; exit 1; }
printf 'Processing file "%s"...\n\n' "$last"; /bin/cat "$DATA/info.txt"; exit 1`)
	v, got = run(t, newCall(t, "info", nil, "testdata/tone.opus"))
	if v.Exit != 0 {
		t.Fatalf("%+v", v)
	}
	check(t, got, fields{"valid": false, "warning_count": 1, "error_count": 1})
	if list, _ := got["problems"].([]string); len(list) != 2 || list[0] != "ERROR: two" || list[1] != "WARNING: one more" {
		t.Error(list)
	}
}

// infoRefuses stands in for providertest.Refuses, which needs a command with a dry run.
func infoRefuses(t *testing.T, input string, want contract.Verdict) {
	t.Helper()
	if v, data := run(t, newCall(t, "info", nil, input)); v != want || data != nil {
		t.Errorf("%+v %v", v, data)
	}
}

func TestInfoFailures(t *testing.T) {
	failed := contract.Verdict{Lead: contract.Runtime, Exit: contract.ExitRuntime}
	other := contract.Verdict{Lead: client.CodeFormatUnsupported, Exit: contract.ExitUsage}
	const start = `printf 'Processing file "%s"...\n\n' "$last"; `
	for name, tc := range map[string]struct {
		script string
		want   contract.Verdict
	}{
		"no text":         {`exit 0`, failed},
		"unknown exit":    {start + `exit 2`, failed},
		"exit without it": {start + `exit 1`, failed},
		"unknown problem": {start + `echo "Something else"; exit 1`, failed},
		"no facts":        {start + `[ -n "$quiet" ] || echo "New logical stream (#1, serial: 00000007): type opus"; exit 0`, failed},
		"missing fact":    {`[ -n "$quiet" ] || { ` + start + `/usr/bin/grep -v Channels "$DATA/info.txt"; exit 0; }`, failed},
		"changed fact":    {`[ -n "$quiet" ] || { ` + start + `/usr/bin/sed 's/Channels: 1/Channels: one/' "$DATA/info.txt"; exit 0; }`, failed},
		"another stream":  {start + `[ -n "$quiet" ] || echo "New logical stream (#1, serial: 00000007): type FLAC"; exit 0`, other},
		"no Ogg":          {start + `echo "WARNING: Hole in data"; echo 'ERROR: No Ogg data found in file "x".'; echo "Input probably not Ogg."; exit 1`, other},
	} {
		t.Run(name, func(t *testing.T) {
			fakeTools(t, tc.script)
			dir := folder(t)
			infoRefuses(t, dir+"/tone.opus", tc.want)
		})
	}
	fakeTools(t, "")
	infoRefuses(t, "none.opus", contract.Verdict{Lead: contract.UsageInvalid, Exit: contract.ExitUsage})
}
