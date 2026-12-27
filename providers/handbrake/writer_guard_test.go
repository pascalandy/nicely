package handbrake

import (
	"fmt"
	"os"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestWriterGuard(t *testing.T) {
	codes := providertest.WriterCodes{Create: contract.ConfirmationRequired, Force: contract.Runtime}
	providertest.CompetingWriter(t, Provider, "handbrake preset write", "out.json", func(t *testing.T, output, action string) provider.Call {
		bin := t.TempDir()
		script := `#!/bin/sh
if [ "$1" = --version ]; then echo "HandBrake 1.11.2";exit 0;fi
` + action + `
while [ "$#" -gt 1 ] && [ "$1" != --preset-export-file ];do shift;done
echo '{"VersionMajor":1,"VersionMinor":1,"VersionMicro":0,"PresetList":[{"PresetName":"Preset"}]}' > "$2"
`
		if err := os.WriteFile(bin+"/HandBrakeCLI", []byte(script), 0o700); err != nil {
			t.Fatal(err)
		}
		t.Setenv("PATH", bin)
		return testCall(t, "preset write", "Preset", output)
	}, codes)
	providertest.CompetingWriter(t, Provider, "handbrake encode", "out.mkv", func(t *testing.T, output, action string) provider.Call {
		bin := t.TempDir()
		script := `#!/bin/sh
if [ "$1" = --version ]; then echo "HandBrake 1.11.2"; exit 0; fi
` + action + `
echo video > "$4"
echo "Encode done!" >&2
`
		if err := os.WriteFile(bin+"/HandBrakeCLI", []byte(script), 0o700); err != nil {
			t.Fatal(err)
		}
		t.Setenv("PATH", bin)
		input := t.TempDir() + "/in.mkv"
		if err := os.WriteFile(input, []byte("video"), 0o600); err != nil {
			t.Fatal(err)
		}
		return testCall(t, "encode", input, output)
	}, codes)
	providertest.CompetingWriter(t, Provider, "handbrake queue run", "out.mkv", func(t *testing.T, output, action string) provider.Call {
		bin := t.TempDir()
		script := `#!/bin/sh
if [ "$1" = --version ]; then echo "HandBrake 1.11.2"; exit 0; fi
` + action + `
out=$(/usr/bin/sed -n 's/.*"File":"\([^"]*\)".*/\1/p' "$2")
echo video > "$out"
echo "Encode done!" >&2
`
		if err := os.WriteFile(bin+"/HandBrakeCLI", []byte(script), 0o700); err != nil {
			t.Fatal(err)
		}
		t.Setenv("PATH", bin)
		input := t.TempDir() + "/in.mkv"
		if err := os.WriteFile(input, []byte("video"), 0o600); err != nil {
			t.Fatal(err)
		}
		queue := t.TempDir() + "/queue.json"
		data := fmt.Sprintf(`[{"Job":{"Source":{"Path":%q},"Destination":{"File":%q}}}]`, input, output)
		if err := os.WriteFile(queue, []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
		return testCall(t, "queue run", queue)
	}, codes)
}
