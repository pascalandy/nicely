package client

import (
	"errors"
	"os"
	"testing"

	"github.com/pascalandy/nicely/sdk/platform"
)

func TestGeneratedPublication(t *testing.T) {
	for _, kind := range []string{"pages", "streams"} {
		for _, phase := range []string{"control", "probe", "during", "linked", "input"} {
			t.Run(kind+"/"+phase, func(t *testing.T) {
				d := t.TempDir()
				in, first, second := d+"/in.pdf", d+"/out-1.pdf", d+"/out-2.pdf"
				if kind == "streams" {
					first, second = d+"/doc.json", d+"/data-2"
				}
				for _, p := range []string{in, first, second} {
					if err := os.WriteFile(p, []byte("original"), 0o600); err != nil {
						t.Fatal(err)
					}
				}
				if phase == "input" || phase == "linked" {
					if err := os.Remove(second); err != nil {
						t.Fatal(err)
					}
					if phase == "input" {
						if err := os.Link(in, second); err != nil {
							t.Fatal(err)
						}
					} else {
						if err := os.WriteFile(d+"/private", []byte("private"), 0o600); err != nil {
							t.Fatal(err)
						}
						if err := os.Symlink("private", second); err != nil {
							t.Fatal(err)
						}
					}
				}
				ctx, err := platform.PrepareOutputs(t.Context(), []string{first}, d)
				if err != nil {
					t.Fatal(err)
				}
				script := `#!/bin/sh
for arg;do
 case "$arg" in --json-stream-prefix=*) prefix="${arg#*=}";; esac
done
`
				if phase == "during" {
					script += `echo competing > "` + second + `"
`
				}
				if phase == "probe" {
					if err := os.WriteFile(second, []byte("competing\n"), 0o600); err != nil {
						t.Fatal(err)
					}
				}
				script += `if [ -n "$prefix" ];then
echo contents > "$prefix-2"
printf '{"qpdf":[{},{"obj:2 0 R":{"stream":{"datafile":"%s-2"}}}]}' "$prefix" > "$arg"
else
for n in 1 2;do
file="${arg%\%d.pdf}$n.pdf"
echo page > "$file"
echo "qpdf: wrote file $file"
done
fi
`
				bin := t.TempDir()
				if err := os.WriteFile(bin+"/qpdf", []byte(script), 0o700); err != nil {
					t.Fatal(err)
				}
				t.Setenv("PATH", bin)
				if kind == "pages" {
					_, err = NewDirect().PageSplit(ctx, PageSplitReq{Input: in, Output: d + "/out-%d.pdf"})
				} else {
					_, err = NewDirect().JSONWrite(ctx, JSONWriteReq{Input: in, Output: first, StreamPrefix: d + "/data", StreamData: "file", Version: 2})
				}
				if phase == "input" {
					if err == nil {
						t.Error("accepted input alias")
					}
					if b, e := os.ReadFile(in); e != nil || string(b) != "original" {
						t.Error("input changed")
					}
					if b, e := os.ReadFile(first); e != nil || string(b) != "original" {
						t.Error("primary changed")
					}
					return
				}
				if phase == "linked" {
					if err != nil {
						t.Fatal(err)
					}
					if st, e := os.Lstat(second); e != nil || !st.Mode().IsRegular() || st.Mode().Perm() != 0o600 {
						t.Fatalf("private target mode lost: %v %v", st, e)
					}
					if b, e := os.ReadFile(d + "/private"); e != nil || string(b) != "private" {
						t.Error("target changed")
					}
					return
				}
				if phase == "control" {
					if err != nil {
						t.Fatal(err)
					}
					for _, p := range []string{first, second} {
						if b, e := os.ReadFile(p); e != nil || len(b) == 0 || string(b) == "original" {
							t.Fatalf("missing result %q %v", b, e)
						}
					}
					return
				}
				if !errors.Is(err, platform.ErrOutputChanged) {
					t.Fatalf("expected conflict, got %v", err)
				}
				for p, want := range map[string]string{first: "original", second: "competing\n"} {
					if b, e := os.ReadFile(p); e != nil || string(b) != want {
						t.Fatalf("%s: %q %v", p, b, e)
					}
				}
			})
		}
	}
}

func TestSplitPercentInFolder(t *testing.T) {
	dir := t.TempDir() + "/100%done"
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	input := dir + "/input.pdf"
	if err := os.WriteFile(input, []byte("pdf"), 0o600); err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	script := `#!/bin/sh
for template; do :; done
case "${template%/*}" in *%d*) exit 2;; esac
n=1
while [ "$n" -le 101 ]; do
 file=$(printf '%s/page-%03d.pdf' "${template%/*}" "$n")
 echo page > "$file"
 echo "qpdf: wrote file $file"
 n=$((n+1))
done
`
	if err := os.WriteFile(bin+"/qpdf", []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	result, err := NewDirect().PageSplit(t.Context(), PageSplitReq{Input: input, Output: dir + "/out-%d.pdf"})
	if err != nil || len(result.Files) != 101 || result.Files[100] != dir+"/out-101.pdf" {
		t.Fatalf("pages: %d, %v", len(result.Files), err)
	}
	if b, e := os.ReadFile(result.Files[100]); e != nil || string(b) != "page\n" {
		t.Fatalf("last page: %q %v", b, e)
	}
}
