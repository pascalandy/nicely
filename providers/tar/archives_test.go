package tar

import (
	"archive/tar"
	"os"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/providers/tar/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/providertest"
)

// TestIncompleteArchives gives archives that GNU tar reads with exit 0.
func TestIncompleteArchives(t *testing.T) {
	whole := archive(t, "alpha", file("a.txt"), file("empty"))
	zeros := archive(t, strings.Repeat("\x00", 1024), file("z"), file("later"))
	for name, tc := range map[string]struct{ content, end string }{
		"cut after a file of zeros": {zeros[:1536], "3"},
		"cut between members":       {whole[:1024], "2"},
		"one zero block":            {whole[:2048], "3"},
		"a second archive":          {whole + whole, "3"},
		"data after the end":        {whole + strings.Repeat("more", 128), "3"},
		"a part of a block":         {whole + "more", "3"},
		"cut inside the last zeros": {whole + strings.Repeat("\x00", 700), "3"},
	} {
		t.Run(name, func(t *testing.T) {
			folder(t)
			install(t, "")
			t.Setenv("END", tc.end)
			write(t, "bad.tar", tc.content)
			want := contract.Verdict{Lead: client.CodeInvalidArchive, Exit: contract.ExitUsage}
			for _, line := range []string{"append bad.tar out a.txt", "update bad.tar out a.txt", "delete bad.tar out a.txt", "concatenate bad.tar a.tar out", "concatenate a.tar bad.tar out", "extract-file bad.tar a.txt out", "extract bad.tar new"} {
				providertest.Refuses(t, Provider, callOf(t, line), want, "bad.tar", "box")
			}
			for _, line := range []string{"list bad.tar", "compare bad.tar box"} {
				if out, v, _ := run(t, line); v != want {
					t.Errorf("%s: %+v %+v", line, v, out)
				}
			}
		})
	}
	folder(t)
	install(t, "")
	write(t, "padded.tar", whole+strings.Repeat("\x00", 1024))
	if out, _, _ := run(t, "list padded.tar"); data(out)["entries"] != 3 {
		t.Errorf("zeros after the end: %+v", out)
	}
}

func TestDamagingDelete(t *testing.T) {
	folder(t)
	install(t, "")
	result(t, archive(t, "other", file("a.txt")))
	want := contract.Verdict{Lead: client.CodeFormatLimit, Exit: contract.ExitUsage}
	if out, v, _ := run(t, "delete a.tar out empty"); v != want {
		t.Errorf("%+v %+v", v, out)
	}
	install(t, `[ "$1" = --delete ] && kill -ABRT $$`)
	if out, v, _ := run(t, "delete a.tar out empty"); v != want {
		t.Errorf("an abort: %+v %+v", v, out)
	}
	if _, err := os.Lstat("out"); err == nil {
		t.Error("a damaged archive was published")
	}
}

func TestDeleteFolder(t *testing.T) {
	folder(t)
	install(t, "")
	in := header{Name: "d/", Typeflag: tar.TypeDir, Mode: 0o755}
	write(t, "deep.tar", archive(t, "alpha", in, file("d/x"), file("d2"), file("d/y/z")))
	result(t, archive(t, "alpha", file("d2")))
	if out, _, _ := run(t, "delete deep.tar out d"); data(out)["entries_changed"] != 3 || data(out)["entries"] != 1 {
		t.Errorf("%+v", out)
	}
}

func TestExcludedSpecialFile(t *testing.T) {
	folder(t)
	install(t, "")
	if err := os.Rename("pipe", "box/pipe"); err != nil {
		t.Fatal(err)
	}
	inside := header{Name: "box/", Typeflag: tar.TypeDir, Mode: 0o755}
	write(t, "box/a.txt", "alpha")
	result(t, archive(t, "alpha", inside, file("box/a.txt")))
	if out, _, _ := run(t, "create out box --exclude=pipe"); data(out)["entries"] != 2 {
		t.Errorf("%+v", out)
	}
	result(t, archive(t, "alpha", inside, file("box/a.txt"), header{Name: "box/pipe", Typeflag: tar.TypeFifo}))
	for _, line := range []string{"create new box", "create new box --exclude=other"} {
		if out, v, _ := run(t, line); v.Lead != client.CodeUnsupportedFile {
			t.Errorf("%s: %+v %+v", line, v, out)
		}
	}
}

// TestPaths covers the paths that a text cleaner would change.
func TestPaths(t *testing.T) {
	folder(t)
	install(t, "")
	for _, dir := range []string{"far/away/deep", "far/in/sub", "in"} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink("far/away", "link"); err != nil {
		t.Fatal(err)
	}
	write(t, "far/in/sub/x", "alpha")
	write(t, "-dash", "alpha")
	for _, tc := range []struct{ line, made, stored string }{
		{"create link/../out a.txt", "far/out", "a.txt"},
		{"create -out -dash", "-out", "-dash"},
		{"append a.tar -copy a.txt", "-copy", ""},
	} {
		if tc.stored != "" {
			result(t, archive(t, "alpha", file(tc.stored)))
		} else {
			result(t, archive(t, "alpha", file("a.txt"), file("empty"), file("a.txt")))
		}
		if out, _, _ := run(t, tc.line+" --dry-run"); len(out.Errors) != 0 {
			t.Errorf("%s: dry run: %+v", tc.line, out)
		}
		if _, err := os.Lstat(tc.made); err == nil {
			t.Errorf("%s: the dry run wrote", tc.line)
		}
		if out, _, _ := run(t, tc.line); len(out.Errors) != 0 {
			t.Errorf("%s: %+v", tc.line, out)
		}
		if _, err := os.Lstat(tc.made); err != nil {
			t.Error(err)
		}
	}
	// The folder is far/in, and not the folder in beside the link.
	tree := []header{{Name: "in/", Typeflag: tar.TypeDir, Mode: 0o755}, {Name: "in/sub/", Typeflag: tar.TypeDir, Mode: 0o755}, file("in/sub/x")}
	result(t, archive(t, "alpha", tree...))
	if out, _, _ := run(t, "create tree link/../in"); data(out)["entries"] != 3 {
		t.Errorf("%+v", out)
	}
	// tar stores the content of a folder that ends in .. without a prefix.
	if err := os.Chdir("far/in/sub"); err != nil {
		t.Fatal(err)
	}
	result(t, archive(t, "alpha", header{Name: "./", Typeflag: tar.TypeDir, Mode: 0o755}, header{Name: "sub/", Typeflag: tar.TypeDir, Mode: 0o755}, file("sub/x")))
	for _, line := range []string{"create ../../../up ..", "create ../../../up2 ../sub/.."} {
		if out, _, _ := run(t, line); data(out)["entries"] != 3 {
			t.Errorf("%s: %+v", line, out)
		}
	}
	if err := os.Chdir("../../.."); err != nil {
		t.Fatal(err)
	}
	for line, code := range map[string]contract.Code{
		"create new absent/../a.txt":           client.CodeFileNotFound,
		"create absent/../new a.txt":           contract.UsageInvalid,
		"append absent/../a.tar new a.txt":     client.CodeFileNotFound,
		"extract a.tar absent/../new":          contract.UsageInvalid,
		"extract-file a.tar a.txt absent/../n": contract.UsageInvalid,
	} {
		for _, mode := range []string{" --dry-run", ""} {
			if out, v, _ := run(t, line+mode); v.Lead != code {
				t.Errorf("%s: %+v %+v", line+mode, v, out)
			}
		}
	}
}
