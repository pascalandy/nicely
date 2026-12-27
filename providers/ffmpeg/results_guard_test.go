package ffmpeg

import (
	"os"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestResultsGuard(t *testing.T) {
	items := []string{`printf 'frame=5\nprogress=end\n'`, `echo 'bench: utime=0.1s stime=0.2s rtime=0.3s' >&2`}
	providertest.RequiresAll(t, Provider, "ffmpeg verify", items, func(t *testing.T, results []string) providertest.FileCase {
		bin, dir := t.TempDir(), t.TempDir()
		script := "#!/bin/sh\nif [ \"$1\" = -version ]; then echo 'ffmpeg version 9.1'; exit 0; fi\n" + strings.Join(results, "\n") + "\nexit 0\n"
		if err := os.WriteFile(bin+"/ffmpeg", []byte(script), 0o700); err != nil {
			t.Fatal(err)
		}
		t.Setenv("PATH", bin)
		writeSample(t, dir+"/in.mp4")
		c := testCall(t, "verify", dir+"/in.mp4")
		c.Flags["benchmark"], c.Flags["progress"] = "true", "true"
		return providertest.FileCase{Call: c, Protected: []string{dir}}
	})
}
