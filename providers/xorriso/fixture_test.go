package xorriso

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
)

// fake answers as xorriso does. FAKE holds the reports of the given image in old, and those of the result in new.
const fake = `#!/bin/sh
if [ "$1" = -version ]; then echo 'xorriso 1.5.8.pl02'; exit 0; fi
[ "$1" = -no_rc ] && [ "$TZ" = UTC ] && [ "$LC_ALL" = C ] && [ -z "$SOURCE_DATE_EPOCH" ] || exit 9
side=old
report() { [ ! -e "$FAKE/$side/$1" ] || /bin/cat "$FAKE/$side/$1"; }
EXTRA
while [ $# -gt 0 ]; do
case "$1" in
-print) echo "$2"; shift;;
-report_about) about="$2"; shift;;
-indev) case "$2" in */.ncly-*) side=new;; esac; shift;;
-dev|-outdev) out="${2#stdio:}"; shift;;
-o) out="$2"; made=1; shift;;
-find) if [ "$3" = -exec ]; then report "$4"; else report names; fi;;
-commit) /bin/cp "$FAKE/result.iso" "$out"; made=;;
-print_size) if [ -n "$made" ]; then made=; exec >&2; fi; echo 'Image size   : 10s';;
-blank) : > "$out"; echo blank > "$out";;
-truncate_overwritable) /bin/cp "$FAKE/result.iso" "$out";;
-extract|-extract_boot_images) for last; do :; done; /bin/cp -R "$FAKE/tree" "$last"; [ "$about" = NOTE ] && for f in "$last"/*; do echo "$f : offset=34816 size=${PLACE:-5}"; done >&2; exit 0;;
-extract_single) printf alpha > "$3"; exit 0;;
-extract_cut) printf lph > "$5"; exit 0;;
-concat) printf alphabeta > "$3"; exit 0;;
-paste_in) printf 0alpha6789 > "$3"; exit 0;;
-pvd_info|-toc|-report_el_torito|-assess_indev_features|-getfacl|-getfattr|-lsattrd|-get_projid|-show_stream|-du|-check_media|-check_md5_r|-compare_r|-mount_cmd) report "$1";;
esac
shift
done
[ -z "$made" ] || /bin/cp "$FAKE/result.iso" "$out"
exit 0
`

const block = 2048

type entry struct{ kind, name, content string }

func file(name, content string) entry { return entry{"-rw-r--r--", name, content} }

func folder(name string) entry { return entry{"drwxr-xr-x", name, ""} }

func link(name, target string) entry { return entry{"lrwxrwxrwx", name, target} }

var tree = []entry{folder("/"), file("/a.txt", "alpha"), folder("/d"), file("/d/b.txt", "beta"), link("/s", "a.txt")}

// image builds the bytes of an image, and writes what xorriso reports about it.
func image(t *testing.T, side string, entries []entry, extra map[string]string) string {
	t.Helper()
	dir := filepath.Join(os.Getenv("FAKE"), side)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	var data bytes.Buffer
	reports := map[string]string{
		"-pvd_info": "Volume Id    : ONE\nPublisher Id : \nCreation Time: 2026010203040500\n",
		"-toc":      "ISO session  :   1 ,        32 ,        33s , ONE\n", "report_lba": "Report layout: xt , Startlba ,   Blocks , Filesize , ISO image path\n",
		"-assess_indev_features": "Indev feature: rockridge=1\nIndev feature: joliet=0\n",
		"-getfacl":               "# file: a.txt\nuser::rw-\n\n", "-getfattr": "# file: a.txt\nuser.k=\"v\\0401\"\n\n",
		"-lsattrd": "-----a---------------- '/a.txt'\n", "-get_projid": "        42 '/a.txt'\n",
		"-show_stream": "'/a.txt' < --zisofs-decode:pz:32k < image:'/a.txt'\n", "-du": "      3 '/d'\n     12 '/'\n",
		"-check_media": "Media region :          0 ,         20 , + good\nMD5 tag range:          0 ,         18 , + md5_match\n",
		"-check_md5_r": "File contents and their MD5 checksums match.\n", "-compare_r": "Both file objects match as far as expectable.\n",
		"-mount_cmd": "mount -t iso9660 -o loop,ro 'one.iso' '/mnt/x'\n", "names": "", "-report_el_torito": "",
	}
	for _, e := range entries {
		size, target := len(e.content), ""
		switch e.kind[0] {
		case 'l':
			size, target = 0, " -> '"+e.content+"'"
		case '-':
			reports["report_lba"] += fmt.Sprintf("File data lba:  0 , %8d , %8d , %8d , '%s'\n", 17+data.Len()/block, 1, size, e.name)
			data.WriteString(e.content + strings.Repeat("\x00", block-size))
		}
		reports["lsdl"] += fmt.Sprintf("%s    1 1000     1000     %8d Jan  2  2026 '%s'%s\n", e.kind, size, e.name, target)
		reports["show_time"] += "Jan 02 03:04:05 2026  '" + e.name + "'\n"
		reports["names"] += "'" + e.name + "'\n"
	}
	for name, text := range extra {
		reports[name] = text
	}
	for name, text := range reports {
		write(t, filepath.Join(dir, name), text)
	}
	head := make([]byte, 17*block)
	copy(head[16*block:], "\x01CD001\x01")
	binary.LittleEndian.PutUint32(head[16*block+80:], uint32(17+data.Len()/block))
	return string(head) + data.String()
}

func result(t *testing.T, entries []entry, extra map[string]string) {
	t.Helper()
	write(t, os.Getenv("FAKE")+"/result.iso", image(t, "new", entries, extra))
}

func write(t *testing.T, name, content string) {
	t.Helper()
	if err := os.WriteFile(name, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func install(t *testing.T, extra string) {
	t.Helper()
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "xorriso"), []byte(strings.Replace(fake, "EXTRA", extra, 1)), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
}

// workspace holds the inputs of each test, and becomes the current folder.
func workspace(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Chdir(dir)
	t.Setenv("FAKE", t.TempDir())
	t.Setenv("SOURCE_DATE_EPOCH", "soon")
	one := image(t, "old", tree, nil)
	write(t, "one.iso", one)
	write(t, "cut.iso", one[:18*block])
	write(t, "junk.iso", "junk")
	write(t, "kept", "kept")
	write(t, "new.txt", "new")
	write(t, "digits", "0123456789")
	for _, name := range []string{"src/d", "box", os.Getenv("FAKE") + "/tree/d"} {
		if err := os.MkdirAll(name, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, root := range []string{"src", os.Getenv("FAKE") + "/tree"} {
		write(t, root+"/a.txt", "alpha")
		write(t, root+"/d/b.txt", "beta")
		if err := os.Symlink("a.txt", root+"/s"); err != nil {
			t.Fatal(err)
		}
	}
	write(t, "box/a.txt", "mine")
	if err := os.Symlink("/dev/null", "drive"); err != nil {
		t.Fatal(err)
	}
	return dir
}

func special(t *testing.T) {
	t.Helper()
	if err := syscall.Mkfifo("pipe", 0o600); err != nil {
		t.Fatal(err)
	}
	write(t, "secret", "secret")
	if err := os.Chmod("secret", 0); err != nil {
		t.Fatal(err)
	}
}

func printer(t *testing.T) *i18n.Printer {
	t.Helper()
	sub, err := fs.Sub(locales, "locales")
	if err != nil {
		t.Fatal(err)
	}
	bundle, err := i18n.Load(i18n.Locales(), sub)
	if err != nil {
		t.Fatal(err)
	}
	return bundle.Printer("en")
}

func registry(t *testing.T) contract.Registry {
	t.Helper()
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	return m.Registry()
}

func callOf(t *testing.T, line string) provider.Call {
	t.Helper()
	words := strings.Fields(line)
	call := provider.Call{Path: "xorriso " + words[0], Flags: map[string]string{}, Lists: map[string][]string{}, Printer: printer(t), Mode: contract.NonInteractive}
	for _, word := range words[1:] {
		name, value, found := strings.Cut(strings.TrimPrefix(word, "--"), "=")
		switch {
		case !strings.HasPrefix(word, "--"):
			call.Args = append(call.Args, word)
		case name == "exclude" || name == "xattr":
			call.Lists[name] = append(call.Lists[name], value)
		case found:
			call.Flags[name] = value
		default:
			call.Flags[name] = "true"
		}
	}
	return call
}

func run(t *testing.T, line string) (contract.Outcome, contract.Verdict, string) {
	t.Helper()
	var text bytes.Buffer
	call := callOf(t, line)
	call.Stdout = &text
	out := Provider.Handlers[call.Path](t.Context(), call)
	return out, registry(t).Decide(out), text.String()
}

func private(t *testing.T, dir string) {
	t.Helper()
	left, err := filepath.Glob(filepath.Join(dir, ".ncly-*"))
	if err != nil || len(left) != 0 {
		t.Errorf("private folders stay: %v %v", left, err)
	}
}

func data(out contract.Outcome) fields {
	values, _ := out.Data.(fields)
	return values
}
