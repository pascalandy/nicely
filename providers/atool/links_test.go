package atool

import (
	"archive/tar"
	"os"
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
	makeTar(t, "hard-up.tar", tar.Header{Name: "a"}, hard("b", "../out"))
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
	link := tar.Header{Name: "l", Typeflag: tar.TypeSymlink, Linkname: "/etc"}
	makeTar(t, "twice-folder.tar", link, tar.Header{Name: "l/", Typeflag: tar.TypeDir}, tar.Header{Name: "l/x"})
	makeTar(t, "twice-file.tar", link, tar.Header{Name: "./l"})
	for _, name := range []string{"twice-folder.tar", "twice-file.tar"} {
		for _, line := range []string{"extract " + name, "extract-to out " + name, "repack " + name + " new.zip"} {
			providertest.Refuses(t, Provider, newCall(t, line, flags{}), contract.Verdict{Lead: client.CodeUnsafeArchive, Exit: contract.ExitUsage}, dir)
		}
		refuses(t, "diff hard.tar "+name, nil, client.CodeUnsafeArchive, contract.ExitUsage)
	}
	makeTar(t, "link.tar", link)
	refuses(t, "cat link.tar l", nil, client.CodeUnsupported, contract.ExitUsage)
	refuses(t, "cat hard.tar h/b", nil, client.CodeUnsupported, contract.ExitUsage)
	refuses(t, "cat hard.tar h/a h/b", nil, client.CodeUnsupported, contract.ExitUsage)
}

// The listing of the real tar hides the start of a bad target, and a real helper follows a link that a folder replaces.
func TestRealLinks(t *testing.T) {
	useReal(t)
	outside := t.TempDir()
	inFolder(t, map[string]string{"f": "x"})
	hard := func(target string) tar.Header { return tar.Header{Name: "b", Typeflag: tar.TypeLink, Linkname: target} }
	makeTar(t, "bad.tar", tar.Header{Name: "a"}, hard("../../etc/passwd"))
	makeTar(t, "inside.tar", tar.Header{Name: "a"}, hard("../a"))
	makeTar(t, "twice.tar", tar.Header{Name: "l", Typeflag: tar.TypeSymlink, Linkname: outside}, tar.Header{Name: "l/", Typeflag: tar.TypeDir, Mode: 0o755}, tar.Header{Name: "l/x"})
	for _, name := range []string{"bad.tar", "twice.tar"} {
		refuses(t, "extract-to out "+name, nil, client.CodeUnsafeArchive, contract.ExitUsage)
		refuses(t, "extract-to out "+name, flags{"dry-run": "true"}, client.CodeUnsafeArchive, contract.ExitUsage)
	}
	// tar removes ../ here, and the link stays inside.
	done(t, "extract-to in inside.tar", nil)
	write(t, map[string]string{"-x/f": "x"})
	refuses(t, "create o.7z -x/f", nil, client.CodeUnsupported, contract.ExitUsage)
	done(t, "create o.7z -x", nil)
	if left, err := os.ReadDir(outside); err != nil || len(left) != 0 {
		t.Errorf("outside: %v %v", left, err)
	}
}
