package rsgain

import (
	"testing"

	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestWriterGuard(t *testing.T) {
	providertest.CompetingWriter(t, Provider, "rsgain tag", "out.mp3", func(t *testing.T, output, action string) provider.Call {
		dir := fixtures(t)
		fake(t, action+answer)
		return provider.Call{Path: "rsgain tag", Args: []string{dir + "/song.mp3"}, Flags: flags{"output": output}, Printer: printer(t)}
	})
}
