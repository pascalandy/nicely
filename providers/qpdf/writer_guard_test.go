package qpdf

import (
	"os"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestWriterGuard(t *testing.T) {
	codes := providertest.WriterCodes{Create: contract.Runtime, Force: contract.Runtime}
	providertest.CompetingWriter(t, Provider, "qpdf linearize", "out.pdf", func(t *testing.T, output, action string) provider.Call {
		bin := t.TempDir()
		script := `#!/bin/sh
if [ "$1" = --version ]; then echo "qpdf version 12.4.2"; exit 0; fi
` + action + `
for out; do :; done; echo pdf > "$out"
`
		if err := os.WriteFile(bin+"/qpdf", []byte(script), 0o700); err != nil {
			t.Fatal(err)
		}
		t.Setenv("PATH", bin)
		input := t.TempDir() + "/in.pdf"
		writeSample(t, input)
		return testCall(t, "linearize", input, output)
	}, codes)
}
