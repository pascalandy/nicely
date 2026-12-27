package opustools

import (
	"testing"

	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestDamageGuard(t *testing.T) {
	providertest.DamagedFile(t, Provider, "opustools encode", []byte(readFile(t, "testdata/tone.wav")), func(t *testing.T, b []byte) providertest.FileCase {
		fakeTools(t, "")
		dir := t.TempDir()
		input := writeFile(t, dir+"/tone.wav", string(b))
		return providertest.FileCase{Call: newCall(t, "encode", nil, input, dir+"/out.opus"), Protected: []string{dir}}
	})
}
