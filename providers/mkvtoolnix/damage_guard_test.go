package mkvtoolnix

import (
	"testing"

	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestDamageGuard(t *testing.T) {
	providertest.DamagedFile(t, Provider, "mkvtoolnix merge", []byte(film("matroska", 1, 2)), func(t *testing.T, data []byte) providertest.FileCase {
		s := tool(t, "")
		put(t, s.dir+"/a.mkv", string(data))
		return providertest.FileCase{Call: newCall(t, "merge", nil, s.dir+"/out.mkv", s.dir+"/a.mkv"), Protected: []string{s.dir}}
	})
}
