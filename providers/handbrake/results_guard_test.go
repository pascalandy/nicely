package handbrake

import (
	"os"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestResultsGuard(t *testing.T) {
	items := []string{
		`Version: {"Version":{"Major":1,"Minor":11,"Point":2}}`,
		`JSON Title Set: {"TitleList":[{"Index":1,"Path":"in.mkv","Container":"mkv","VideoCodec":"h264","Geometry":{"Width":320,"Height":240,"PAR":{"Num":1,"Den":1}},"FrameRate":{"Num":24,"Den":1},"Duration":{"Hours":0,"Minutes":0,"Seconds":1,"Ticks":90000}}]}`,
	}
	providertest.RequiresAll(t, Provider, "handbrake scan", items, func(t *testing.T, results []string) providertest.FileCase {
		bin, dir := t.TempDir(), t.TempDir()
		script := "#!/bin/sh\nif [ \"$1\" = --version ]; then echo 'HandBrake 1.11.2'; exit 0; fi\nprintf '%s' '" + strings.Join(results, "\n") + "'\n"
		if err := os.WriteFile(bin+"/HandBrakeCLI", []byte(script), 0o700); err != nil {
			t.Fatal(err)
		}
		t.Setenv("PATH", bin)
		if err := os.WriteFile(dir+"/in.mkv", []byte("video"), 0o600); err != nil {
			t.Fatal(err)
		}
		return providertest.FileCase{Call: testCall(t, "scan", dir+"/in.mkv"), Protected: []string{dir}}
	})
}
