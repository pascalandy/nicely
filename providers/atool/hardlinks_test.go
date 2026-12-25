package atool

import (
	"archive/tar"
	"testing"

	"github.com/pascalandy/nicely/providers/atool/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/providertest"
)

// A hard link needs an earlier member as its target, and has no content of its own.
func TestHardlinkRefusals(t *testing.T) {
	useFake(t, "")
	dir := inFolder(t, nil)
	hard := func(name, target string) tar.Header {
		return tar.Header{Name: name, Typeflag: tar.TypeLink, Linkname: target}
	}
	makeTar(t, "hard.tar", tar.Header{Name: "h/a"}, hard("h/b", "h/a"))
	makeTar(t, "hard-abs.tar", tar.Header{Name: "a"}, hard("b", "/etc/passwd"))
	makeTar(t, "hard-up.tar", tar.Header{Name: "a"}, hard("b", "../a"))
	makeTar(t, "hard-below.tar", tar.Header{Name: "l", Typeflag: tar.TypeSymlink, Linkname: "/etc"}, hard("b", "l/passwd"))
	makeTar(t, "hard-link.tar", tar.Header{Name: "l", Typeflag: tar.TypeSymlink, Linkname: "/etc"}, hard("b", "l"), tar.Header{Name: "b/x"})
	for _, tc := range []struct {
		line, member string
		code         contract.Code
	}{
		{"extract hard-abs.tar", "", client.CodeUnsafeArchive},
		{"extract hard-up.tar", "", client.CodeUnsafeArchive},
		{"extract-to out hard-below.tar", "", client.CodeUnsafeArchive},
		{"extract-to out hard-link.tar", "", client.CodeUnsafeArchive},
		{"extract hard.tar", "h/b", client.CodeUnsupported},
	} {
		options := flags{}
		if tc.member != "" {
			options["member"] = tc.member
		}
		providertest.Refuses(t, Provider, newCall(t, tc.line, options), contract.Verdict{Lead: tc.code, Exit: contract.ExitUsage}, dir)
	}
	refuses(t, "cat hard.tar h/b", nil, client.CodeUnsupported, contract.ExitUsage)
	refuses(t, "cat hard.tar h/a h/b", nil, client.CodeUnsupported, contract.ExitUsage)
}
