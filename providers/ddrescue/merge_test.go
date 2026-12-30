package ddrescue

import (
	"strings"
	"testing"

	"github.com/pascalandy/nicely/providers/ddrescue/client"
	"github.com/pascalandy/nicely/sdk/provider"
)

// TestSecondCopy completes an image from a second copy whose own bad start differs from the saved data.
func TestSecondCopy(t *testing.T) {
	folder(t)
	write(t, "second", strings.Repeat("?", 512)+source[512:])
	write(t, "second.map", "0 + 1\n0 512 -\n512 512 +\n")
	fake(t, "1.30", "/usr/bin/tail -c 512 \"$in\" >> \"$out\"; printf '"+head+"0x0 0x400 +\\n' > \"$map\"")
	c := call(t, "resume second half half.map", flags{"force": "true"})
	if v := registry(t).Decide(run(t, c)); v.Lead != client.CodeFilesMismatch {
		t.Fatalf("without a domain: %+v", v)
	}
	c.Flags["domain"] = "second.map"
	if out := run(t, c); len(out.Errors) != 0 || read(t, "half") != source {
		t.Fatalf("%+v", out)
	}
}

func TestPendingChecksOfTwoOutputs(t *testing.T) {
	for command, want := range map[string]string{
		"copy in new new.map":   "link rescue.readability",
		"copy in half new.map":  "rename link rescue.readability",
		"copy in new half.map":  "rename link rescue.readability",
		"copy in half half.map": "rename rescue.readability",
	} {
		folder(t)
		fake(t, "1.30", "exit 1")
		out := run(t, call(t, command, flags{"force": "true", "dry-run": "true"}))
		if len(out.Errors) != 0 {
			t.Fatalf("%s: %+v", command, out)
		}
		var got []string
		for _, check := range out.Data.(fields)["pending_checks"].([]provider.PendingCheck) {
			got = append(got, strings.TrimPrefix(check.ID, "publication."))
		}
		if strings.Join(got, " ") != want {
			t.Errorf("%s: got %v, want %s", command, got, want)
		}
	}
}

func TestFillWithAShortMap(t *testing.T) {
	for content, want := range map[string]int64{halfMap: 0, "0 + 1\n0 256 +\n256 256 -\n": 512} {
		folder(t)
		write(t, "read.map", content)
		fake(t, "1.30", "exit 1")
		out := run(t, call(t, "fill zeros read.map mark new", flags{"status": "bad", "dry-run": "true"}))
		if len(out.Errors) != 0 || out.Data.(fields)["unmapped_bytes"] != want {
			t.Errorf("%q: %+v", content, out)
		}
	}
}
