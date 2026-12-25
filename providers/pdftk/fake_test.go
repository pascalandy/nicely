package pdftk

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
)

// fake stands for pdftk. Its documents are text with one line per page, field, or attachment, and it prints
// the reports, prompts, and messages of sources/pdftk-experiments.txt. EXTRA can act before the operation.
const fake = `#!/bin/sh
[ "$1" != --version ] || { echo 'pdftk port to java 3.3.3 a Handy Tool'; exit 0; }
[ "$LC_ALL" = C.UTF-8 ] && [ -z "$JAVA_TOOL_OPTIONS$_JAVA_OPTIONS$JDK_JAVA_OPTIONS" ] || exit 9
all="$*" files= op= out= data= rest= pass= owner= user=none
ask() { printf 'Please enter a password.\n   It can be empty, or have a maximum of 32 characters:\n'; read -r answer; }
while [ $# -gt 0 ]; do
	case "$1" in
	[A-Z]=*) files="$files ${1#*=}" ;;
	input_pw) shift; ask; pass=$answer ;;
	owner_pw) shift; ask; owner=$answer ;;
	user_pw) shift; ask; user=$answer ;;
	output) shift; out=$1 ;;
	fill_form | background | multibackground | stamp | multistamp | update_info | update_info_utf8) op=$1 data=$2; shift ;;
	cat | shuffle | rotate | burst | generate_fdf | attach_files | unpack_files | dump_data*) op=$1 ;;
	*) rest="$rest $1" ;;
	esac
	shift
done
EXTRA
say() { printf '%s\n' "$*" >&2; }
open() {
	read -r head <"$1"
	[ "$head" != %PDF-2.0 ] || say 'Error: Invalid PDF: unknown.encryption.type.r'
	[ "$head" = %PDF-1.4 ] || { say 'Error: Failed to open input PDF file: '; exit 1; }
	while read -r word a b; do
		[ "$word" = lock ] || continue
		[ "$pass" != "$a" ] || return 0
		if [ "$b" = none ] && [ -z "$pass" ] || [ "$b" = "$pass" ]; then
			say '   has set an owner password (which is not required to handle this PDF).'
			return 0
		fi
		[ -n "$pass" ] && say '   OWNER OR USER PASSWORD REQUIRED, but incorrect' || say '   OWNER OR USER PASSWORD REQUIRED, but not given'
		exit 1
	done <"$1"
}
for f in $files; do open "$f"; done
in=${files# }
in=${in%% *}
report() {
	n=0
	while read -r word a b; do [ "$word" != info ] || printf 'InfoBegin\nInfoKey: %s\nInfoValue: %s\n' "$a" "$b"; [ "$word" != page ] || n=$((n + 1)); done <"$in"
	echo "NumberOfPages: $n"
	while read -r word a b; do [ "$word" != mark ] || printf 'BookmarkBegin\nBookmarkTitle: %s\nBookmarkLevel: 1\nBookmarkPageNumber: %s\n' "$b" "$a"; done <"$in"
	n=0
	while read -r word a b; do
		[ "$word" = page ] || continue
		n=$((n + 1))
		printf 'PageMediaBegin\nPageMediaNumber: %s\nPageMediaRotation: %s\nPageMediaRect: 0 0 200 300\nPageMediaDimensions: 200 300\n' $n "$a"
	done <"$in"
}
copy() {
	n=0
	for f in $files; do
		while read -r word a b; do
			case "$word $rest" in
			%* | lock* | obj*Standard* | field*flatten* | /FlateDecode*uncompress* | /XFA*drop_xfa* | obj*drop_xmp*) continue ;;
			field*) [ "$op" != fill_form ] || b=new ;;
			page*) n=$((n + 1)); [ "$op $rest" != "rotate  ${n}east dont_ask" ] || a=90 ;;
			esac
			case "$word $b" in "obj "*Standard*) continue ;; esac
			echo "$word${a:+ $a}${b:+ $b}"
		done <"$f"
	done
}
write() {
	echo %PDF-1.4
	copy
	case "$op" in
	stamp | background) echo '/Subtype /Form' ;;
	multi*) printf '/Subtype /Form\n/Subtype /Form\n' ;;
	update_info*) echo 'info Title New' ;;
	attach_files)
		for f in $rest; do case "$f" in *.txt) read -r line <"$f"; echo "attach ${f##*/} $line"; echo /EF ;; Data) echo '/AFRelationship /Data' ;; esac; done ;;
	esac
	case "$rest" in *need_app*) echo '/NeedAppearances true' ;; *" compress"*) echo /FlateDecode ;; esac
	[ -z "$owner" ] || printf 'lock %s %s\nobj /Standard /R 4 /P -3904 endobj\n' "$owner" "$user"
	echo %%EOF
}
case "$op" in
dump_data | dump_data_utf8) [ -n "$out" ] && report >"$out" || report ;;
dump_data_fields_utf8) while read -r word a b; do [ "$word" != field ] || printf -- '---\nFieldType: Text\nFieldName: %s\nFieldFlags: 0\nFieldValue: %s\n' "$a" "$b"; done <"$in" ;;
dump_data_annots) printf 'NumberOfPages: 1\n---\nAnnotSubtype: Link\nAnnotRect: 1 2 3.5 4\nAnnotPageNumber: 1\nAnnotActionSubtype: URI\nAnnotActionURI: https://example.com/\n' ;;
generate_fdf) printf '%%FDF-1.2\n%s\n%%%%EOF\n' "${fdf-/Fields [ /T (name) /V (old) ]}" >"$out" ;;
unpack_files) while read -r word a b; do [ "$word" != attach ] || echo "$b" >"$out/$a"; done <"$in" ;;
burst) n=0; while read -r word a b; do [ "$word" = page ] || continue; n=$((n + 1)); printf '%%PDF-1.4\npage %s\n%%%%EOF\n' "$a" >"${out%/*}/$n.pdf"; done <"$in" ;;
*) write >"$out" ;;
esac
`

type flags = map[string]string

func tool(t *testing.T, extra string) {
	t.Helper()
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "pdftk"), []byte(strings.Replace(fake, "EXTRA", extra, 1)), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
}

// documents gives the fixtures of a test folder.
var documents = map[string]string{
	"a.pdf":      "%PDF-1.4\npage 0\npage 0\npage 0\n%%EOF\n",
	"b.pdf":      "%PDF-1.4\npage 90\npage 90\n%%EOF\n",
	"form.pdf":   "%PDF-1.4\npage 0\ninfo Title Old\nmark 1 Start\nfield name old\n/XFA\nobj /Catalog /Metadata 1 0 R endobj\n/FlateDecode\n%%EOF\n",
	"full.pdf":   "%PDF-1.4\npage 0\nattach one.txt first\n/EF\nattach two.txt second\n/EF\n%%EOF\n",
	"twin.pdf":   "%PDF-1.4\npage 0\nattach one.txt first\n/EF\n/EF\n%%EOF\n",
	"locked.pdf": "%PDF-1.4\npage 0\nlock own usr\n%%EOF\n",
	"owned.pdf":  "%PDF-1.4\npage 0\nlock own none\n%%EOF\n",
	"junk.pdf":   "junk\n",
	"aes.pdf":    "%PDF-2.0\n",
	"own.txt":    "own\n",
	"usr.txt":    "usr\n",
	"bad.txt":    "bad\n",
	"accent.txt": "é\n",
	"tab.txt":    "a\tb\n",
	"blank.txt":  "\n",
	"long.txt":   strings.Repeat("x", 33) + "\n",
	"one.txt":    "first\n",
	"new.txt":    "fresh\n",
	"values.fdf": "%FDF-1.2\n%%EOF\n",
	"old":        "old",
}

// folderOf fills a new folder and makes it the current one.
func folderOf(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	for name, data := range documents {
		writeFile(t, filepath.Join(dir, name), data)
	}
	if err := os.Mkdir(filepath.Join(dir, "folder"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	return dir
}

func writeFile(t *testing.T, path, data string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func names(t *testing.T, dir string) string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var list []string
	for _, e := range entries {
		list = append(list, e.Name())
	}
	return strings.Join(list, " ")
}

func registry(t *testing.T) contract.Registry {
	t.Helper()
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	return m.Registry()
}

// newCall reads a flag with several values as words with a comma between them.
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
	single, lists := flags{}, map[string][]string{}
	for name, value := range f {
		if name == "range" || name == "allow" {
			lists[name] = strings.Split(value, ",")
		} else {
			single[name] = value
		}
	}
	return provider.Call{Path: "pdftk " + verb, Args: args, Flags: single, Lists: lists, JSON: true, Printer: bundle.Printer("en")}
}

func run(t *testing.T, c provider.Call) (contract.Verdict, fields) {
	t.Helper()
	out := Provider.Handlers[c.Path](t.Context(), c)
	data, _ := out.Data.(fields)
	return registry(t).Decide(out), data
}
