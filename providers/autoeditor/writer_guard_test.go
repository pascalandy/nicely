package autoeditor

import (
	"strings"
	"testing"

	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestWriterGuard(t *testing.T) {
	providertest.CompetingWriter(t, Provider, "autoeditor edit", "out.mp4", func(t *testing.T, output, action string) provider.Call {
		input := t.TempDir() + "/in.mp4"
		writeSample(t, input)
		stubPrograms(t, `#!/bin/sh
if [ "$1" = --version ]; then echo 31.12.0; exit 0; fi
`+action+`for out; do :; done; echo video > "$out"`, "")
		c := testCall(t, "edit", input)
		c.Flags["output"] = output
		return c
	})
	providertest.CompetingWriter(t, Provider, "autoeditor clip-sequence", "out-0.mp4", func(t *testing.T, output, action string) provider.Call {
		input := t.TempDir() + "/in.mp4"
		writeSample(t, input)
		stubPrograms(t, `#!/bin/sh
if [ "$1" = --version ]; then echo 31.12.0; exit 0; fi
`+action+`for out; do :; done; echo video > "${out%.mp4}-0.mp4"`, "")
		c := testCall(t, "clip-sequence", input)
		c.Flags["output"] = strings.TrimSuffix(output, "-0.mp4") + ".mp4"
		return c
	})
}
