package buku

import (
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
	input := put(t, dir, "Bookmarks", `{"roots":{}}`)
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
