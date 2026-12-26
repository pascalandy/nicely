package fastfetch

import (
	"encoding/base64"
	"encoding/binary"
	"hash/crc32"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/providers/fastfetch/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

// png is a whole image of one pixel.
var png = "\x89PNG\r\n\x1a\n" + chunk("IHDR", "\x00\x00\x00\x01\x00\x00\x00\x01\x08\x00\x00\x00\x00") + chunk("IDAT", "\x78\x9c\x63\x60\x00\x00\x00\x02\x00\x01") + chunk("IEND", "")

func chunk(name, body string) string {
	head := binary.BigEndian.AppendUint32(nil, uint32(len(body)))
	return string(head) + name + body + string(binary.BigEndian.AppendUint32(nil, crc32.ChecksumIEEE([]byte(name+body))))
}

func TestLogoRefusals(t *testing.T) {
	dir := t.TempDir()
	in := func(name string) string { return filepath.Join(dir, name) }
	image, text := write(t, in("i.png"), png), write(t, in("t.txt"), "art")
	write(t, in("empty"), "")
	write(t, in("script.ps"), "%!PS")
	write(t, in("$HOME.png"), png)
	logo := func(kind, source string, flags ...string) provider.Call {
		c := call("render", []string{"os"}, flags...)
		c.Flags["logo-type"] = kind
		if source != "" {
			c.Flags["logo"] = source
		}
		return c
	}
	bad, use := usage(client.CodeLogoInvalid), usage(contract.UsageInvalid)
	refuse(t, dir, []refusal{
		{"unknown logo", unused, call("render", nil, "logo", "nope"), bad},
		{"unknown logo to show", unused, call("logos show", []string{"nope"}), bad},
		{"no small form", unused, logo("small", "z/OS"), bad},
		{"empty text file", unused, logo("file", in("empty")), bad},
		{"image that could be a program", unused, logo("sixel", in("script.ps")), bad},
		{"cut image", unused, logo("iterm", write(t, in("cut.png"), png[:len(png)-20]), "logo-width", "5", "logo-height", "5"), bad},
		{"text file with a NUL", unused, logo("file", write(t, in("nul.txt"), "a\x00b")), bad},
		{"text with a NUL", unused, logo("data", "a\x00b"), use},
		{"text as an image", unused, logo("kitty", text), bad},
		{"image that fastfetch does not draw", "echo another logo", logo("sixel", image), bad},
		{"image without chafa", "echo another logo; echo 'Logo: Image Magick library not found' >&2", logo("chafa", image), bad},
		{"missing file", unused, logo("file-raw", in("nope")), usage(client.CodePathNotFound)},
		{"type without a file", unused, logo("file", ""), use},
		{"text that is an option", unused, logo("data", "--help"), use},
		{"empty text", unused, logo("data-raw", ""), use},
		{"empty logo", unused, call("render", nil, "logo", ""), use},
		{"logo with none", unused, logo("none", "arch"), use},
		{"size of a text logo", unused, logo("file", text, "logo-width", "5"), use},
		{"size out of range", unused, logo("sixel", image, "logo-width", "501"), use},
		{"height out of range", unused, logo("sixel", image, "logo-height", "x"), use},
		{"image without its size", unused, logo("iterm", image, "logo-width", "5"), use},
		{"path that expands", unused, logo("kitty-direct", in("$HOME.png"), "logo-width", "5", "logo-height", "5"), use},
		{"image in a watch", unused, call("watch", nil, "logo", image, "logo-type", "sixel"), use},
	})
}

// TestImages checks that each image type gets a terminal, a private copy, and no cache.
func TestImages(t *testing.T) {
	image := write(t, filepath.Join(t.TempDir(), "i.png"), png)
	t.Setenv("DIRECT", base64.StdEncoding.EncodeToString([]byte(resolved(t, image))))
	fake(t, found+`[ -t 1 ] || exit 3
last=; for word do case "$last" in --logo) logo=$word ;; --logo-type) kind=$word ;; --logo-cache) cache=$word ;; esac; last=$word; done
[ "$cache" = false ] || exit 4
case "$kind" in
sixel) printf '\033Pq' ;;
kitty) printf '\033_Ga' ;;
chafa) printf 'cells' ;;
kitty-direct) printf '\033_G;%s' "$DIRECT" ;;
iterm) printf '\033]1337;File=x' ;;
raw) /bin/cat "$logo" ;;
esac
printf '\nOS: x\n'
`)
	for _, kind := range []string{"sixel", "kitty", "kitty-direct", "iterm", "raw", "chafa"} {
		got := data(t, call("render", []string{"os"}, "logo", image, "logo-type", kind, "logo-width", "4", "logo-height", "2"))
		if got["image"] != true {
			t.Errorf("%s: got %+v", kind, got)
		}
		if kind == "raw" {
			want := base64.StdEncoding.EncodeToString([]byte(png + "\nOS: x\n"))
			if got["text_base64"] != want {
				t.Errorf("raw: got %v, want %v", got["text_base64"], want)
			}
		} else if text, _ := got["text"].(string); !strings.HasSuffix(text, "\nOS: x\n") {
			t.Errorf("%s: got %q", kind, text)
		}
	}
}

func resolved(t *testing.T, path string) string {
	t.Helper()
	out, err := filepath.EvalSymlinks(path)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestTextLogos(t *testing.T) {
	art := write(t, filepath.Join(t.TempDir(), "-$HOME*.txt"), "ART")
	fake(t, found+`last=; for word do [ "$last" = --logo ] && logo=$word; last=$word; done
case "$logo" in /*) /bin/cat "$logo" ;; *) printf '%s' "$logo" ;; esac
echo " $*"
`)
	for _, tc := range []struct{ kind, source, want string }{
		{"file", art, "ART --config none --logo-type file --logo /"},
		{"data", "$1a", "$1a --config none --logo-type data --logo $1a "},
		{"small", "ARCHMERGE", ""},
		{"", "z/os", "z/os --config none --logo-type builtin --logo z/os --structure os --pipe true"},
		{"none", "", " --config none --logo-type none --structure os --pipe true"},
	} {
		c := call("render", []string{"os"})
		if tc.kind != "" {
			c.Flags["logo-type"] = tc.kind
		}
		if tc.source != "" {
			c.Flags["logo"] = tc.source
		}
		if tc.kind == "small" {
			c.Flags["logo"] = "arch"
			tc.want = "arch --config none --logo-type small --logo arch "
		}
		if got := data(t, c)["text"].(string); !strings.HasPrefix(got, tc.want) {
			t.Errorf("%s: got %q, want %q", tc.kind, got, tc.want)
		}
	}
}
