package buku

import (
	"strings"
	"testing"

	"github.com/pascalandy/nicely/providers/buku/client"
	"github.com/pascalandy/nicely/sdk/contract"
)

func TestLocalReads(t *testing.T) {
	fakeTool(t, `case "$1" in -t) printf '     1. old (1)\n\n';exit;; esac`, nil)
	dir := folder(t)
	for _, cmd := range []string{"tag list", "random"} {
		for db, count := range map[string]int{"b.db": 1, "empty.db": 0} {
			v, data := run(t, request(t, dir, cmd, nil, flags{"database": "$D/" + db}))
			if v.Exit != 0 || data["count"] != count {
				t.Errorf("%s %s: %+v %+v", cmd, db, v, data)
			}
		}
	}
}

func TestUnchangedIndexes(t *testing.T) {
	both := "[" + one + "," + two + "]"
	fakeTool(t, "", flags{"AFTER": both})
	dir := folder(t)
	put(t, dir, "b.db", schema+both+"\n")
	refuses(t, request(t, dir, "swap", []string{"1", "2"}, nil), contract.Runtime, dir)
	refuses(t, request(t, dir, "swap", []string{"1", "1"}, nil), usage, dir)
	refuses(t, request(t, dir, "swap", []string{"1", "3"}, nil), client.CodeBookmarkNotFound, dir)
}

func TestPrivateBrowser(t *testing.T) {
	t.Setenv("FIREFOX_PROFILE", "forbidden")
	fakeTool(t, `case "$1" in --ai)
 [ -z "$FIREFOX_PROFILE" ] && [ "$HOME" = "$XDG_RUNTIME_DIR" ] && [ -f "$HOME/.config/chromium/Default/Bookmarks" ] || [ -f "$HOME/Library/Application Support/Chromium/Default/Bookmarks" ] || exit 9
 save '[`+two+`]'; exit;; esac`, flags{"AFTER": "[" + one + "," + two + "]"})
	dir := folder(t)
	input := put(t, dir, "Bookmarks", `{"roots":{"sync_transaction_version":"1","bookmark_bar":{"type":"folder","name":"Bar","children":[{"type":"folder","name":"Nested","children":[{"type":"url","name":"B","url":"https://example.com/b"}]}]}}}`)
	call := request(t, dir, "import", []string{input}, flags{"format": "chromium", "dry-run": "true"})
	before := state(t, dir)
	v, data := run(t, call)
	if v.Exit != 0 || data["added"] != 1 || state(t, dir) != before {
		t.Fatalf("%+v %+v", v, data)
	}
	put(t, dir, "Bookmarks", `{"roots":{}`)
	delete(call.Flags, "dry-run")
	refuses(t, call, client.CodeInputInvalid, dir)
}

func TestSparseRandom(t *testing.T) {
	fakeTool(t, `case "$1 $2" in
	"--reorder title") save '[`+one+`]'; exit;;
	"-p --random") { read -r _; read -r rows; } < "$db"
	[ "$rows" = '[`+one+`]' ] || { echo '[ERROR] No matching index [1]' >&2; exit; }
	[ "$3" = 1 ] && echo "$rows"; exit;;
	esac`, nil)
	dir := folder(t)
	put(t, dir, "b.db", schema+"["+strings.Replace(one, "index\":1", "index\":999999", 1)+"]\n")
	before := state(t, dir)
	got, err := random(t.Context(), request(t, dir, "random", nil, nil))
	if err != nil || len(got.Bookmarks) != 1 || got.Bookmarks[0].Index != 999999 || got.Bookmarks[0].URL != "https://example.com/a" || state(t, dir) != before {
		t.Fatalf("%+v %v", got, err)
	}
}

func TestBrowserTree(t *testing.T) {
	fakeTool(t, `if [ "$1" = --ai ]; then save '[`+two+`]'; exit; fi`, flags{"AFTER": "[" + one + "," + two + "]"})
	dir := folder(t)
	call := request(t, dir, "import", []string{"$D/Bookmarks"}, flags{"format": "chromium"})
	for _, root := range []string{
		`"bad"`, `null`, `{"type":"folder","children":[]}`, `{"type":"folder","name":"Bar","children":null}`,
		`{"type":"folder","name":"Bar","children":[{"type":"url","name":"Good","url":"https://good.invalid/"},{"type":"folder","name":"Nested","children":[{"type":"url","name":"Broken"}]}]}`,
		`{"type":"folder","name":"Bar","children":[{"type":"url","name":null,"url":"https://bad.invalid/"}]}`,
		`{"type":"folder","name":"Bar","children":[{"type":"url","name":"Bad","url":" "}]}`,
		`{"type":"folder","name":"Bar","children":[{"type":"other","name":"Bad"}]}`,
	} {
		put(t, dir, "Bookmarks", `{"roots":{"bookmark_bar":`+root+`}}`)
		refuses(t, call, client.CodeInputInvalid, dir)
	}
	for _, roots := range []string{`{}`, `{"sync_transaction_version":"1","bookmark_bar":{"type":"folder","name":"Bar","children":[]}}`} {
		put(t, dir, "Bookmarks", `{"roots":`+roots+`}`)
		refuses(t, call, client.CodeNoBookmarks, dir)
	}
}
