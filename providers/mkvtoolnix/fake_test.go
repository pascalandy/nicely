package mkvtoolnix

import (
	"encoding/binary"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
)

// fake answers as mkvmerge does. It describes a file with the file beside it that ends in .json, or else with $MADE.
// It writes $COPY as its output. An extra script can act before it.
const fake = `#!/bin/sh
if [ "$1" = --version ]; then echo "mkvmerge v103.0 ('The Darkness') 64-bit"; exit 0; fi
case "$LC_ALL" in *.UTF-8) ;; *) exit 9;; esac
[ -z "$MTX_ENGAGE$MKVMERGE_DEBUG" ] || exit 8
all="$*"
EXTRA
case "$1" in
-J) if [ -f "$2.json" ]; then /bin/cat "$2.json"; else /bin/cat "$MADE"; fi;;
--list-types) printf 'Supported file types:\n  Matroska files [mk3d mkv]\n  TrueHD [thd+ac3 true-hd]\n';;
--list-languages) printf 'English language name | ISO 639-3 code | ISO 639-2 code | ISO 639-1 code\n---+---+---+---\nFrench | fre | fre | fr\nLocal use | qaa-qtz | qaa-qtz |  \n';;
--list-*) printf 'Number | Symbolic name | Description\n---+---+---\n     0 | none | no emphasis   \n    10 | phono_riaa | phono filter (RIAA)\n';;
--capabilities) printf 'VERSION=mkvmerge v103.0\nFLAC\n';;
*)
  out="$3"
  case "$all" in
  *" --no-buttons "*) /bin/cp "$CHAPTERS" "$out";;
  *" --split "*) base="${out%.mkv}"; /bin/cp "$COPY" "$base-001.mkv"; /bin/cp "$COPY" "$base-002.mkv";;
  *) [ "$out" = /dev/null ] || /bin/cp "$COPY" "$out";;
  esac
  if [ -n "$SAYS" ]; then echo "$SAYS"; exit "$ENDS"; fi;;
esac
`

type flags = map[string]string

// element makes one EBML element with a size of eight bytes.
func element(id string, content string) string {
	return id + string(binary.BigEndian.AppendUint64(nil, 1<<56|uint64(len(content)))) + content
}

// film makes a Matroska file with one block of each given track.
func film(docType string, tracks ...byte) string {
	blocks := ""
	for _, t := range tracks {
		blocks += element("\xa3", string([]byte{0x80 | t, 0, 0, 0})+"frame")
	}
	return element("\x1a\x45\xdf\xa3", element("\x42\x82", docType)) +
		element("\x18\x53\x80\x67", element("\xec", "void")+element("\x1f\x43\xb6\x75", blocks))
}

// described gives the answer of -J for a file with these tracks. Each track is a type, then properties.
func described(container string, tracks ...string) string {
	list := []string{}
	for i, t := range tracks {
		kind, properties, _ := strings.Cut(t, " ")
		if properties == "" {
			properties = `"x":0`
		}
		list = append(list, `{"id":`+string(rune('0'+i))+`,"type":"`+kind+`","codec":"C","properties":{"number":`+string(rune('1'+i))+`,`+properties+`}}`)
	}
	return `{"container":{"type":"` + container + `","recognized":true,"supported":true,"properties":{"duration":2000000000}},"tracks":[` +
		strings.Join(list, ",") + `],"attachments":[],"chapters":[{"num_entries":2}],"global_tags":[],"track_tags":[],"errors":[],"identification_format_version":20}`
}

type stage struct {
	dir, copy, made string
}

// tool puts the fake alone on PATH, with an input a.mkv of one video and one audio track.
func tool(t *testing.T, extra string) stage {
	t.Helper()
	bin, aside := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "mkvmerge"), []byte(strings.Replace(fake, "EXTRA", extra, 1)), 0o700); err != nil {
		t.Fatal(err)
	}
	s := stage{t.TempDir(), filepath.Join(aside, "copy"), filepath.Join(aside, "made")}
	for name, value := range map[string]string{"PATH": bin, "COPY": s.copy, "MADE": s.made, "CHAPTERS": aside + "/chapters", "SAYS": "", "ENDS": "0", "MTX_ENGAGE": "cow", "MKVMERGE_DEBUG": "x", "LC_ALL": "C"} {
		t.Setenv(name, value)
	}
	put(t, s.copy, film("matroska", 1, 2))
	put(t, aside+"/chapters", film("matroska")+element("\x18\x53\x80\x67", element("\x10\x43\xa7\x70", element("\x45\xb9",
		element("\xb6", element("\x91", "\x00"))+element("\xb6", element("\x91", "\x3b\x9a\xca\x00"))))))
	put(t, s.made, described("Matroska", "video", "audio"))
	s.input(t, "a.mkv", film("matroska", 1, 2), described("Matroska", "video", "audio"))
	return s
}

func (s stage) input(t *testing.T, name, data, answer string) string {
	t.Helper()
	put(t, filepath.Join(s.dir, name+".json"), answer)
	return put(t, filepath.Join(s.dir, name), data)
}

func put(t *testing.T, path, data string) string {
	t.Helper()
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func registry(t *testing.T) contract.Registry {
	t.Helper()
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	return m.Registry()
}

// newCall gives a call. A flag that repeats goes to Lists.
func newCall(t *testing.T, verb string, f flags, args ...string) provider.Call {
	t.Helper()
	sub, err := fs.Sub(locales, "locales")
	if err != nil {
		t.Fatal(err)
	}
	bundle, err := i18n.Load(i18n.Locales(), sub)
	if err != nil {
		t.Fatal(err)
	}
	c := provider.Call{Path: "mkvtoolnix " + verb, Args: args, Flags: flags{}, Lists: map[string][]string{}, JSON: true, Printer: bundle.Printer("en")}
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, command := range m.Commands {
		if strings.Join(command.Path, " ") != c.Path {
			continue
		}
		for _, declared := range command.Flags {
			if value, set := f[declared.Name]; set && declared.Variadic {
				c.Lists[declared.Name] = strings.Split(value, ";")
			} else if set {
				c.Flags[declared.Name] = value
			}
		}
	}
	if f["dry-run"] != "" {
		c.Flags["dry-run"] = f["dry-run"]
	}
	if len(c.Flags)+len(c.Lists) != len(f) {
		t.Fatalf("%s has no such flag: %v", verb, f)
	}
	return c
}

func run(t *testing.T, c provider.Call) (contract.Verdict, fields) {
	t.Helper()
	out := Provider.Handlers[c.Path](t.Context(), c)
	data, _ := out.Data.(fields)
	return registry(t).Decide(out), data
}

func names(t *testing.T, dir string) string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var list []string
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".json") {
			list = append(list, e.Name())
		}
	}
	return strings.Join(list, " ")
}
