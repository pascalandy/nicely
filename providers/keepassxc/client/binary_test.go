package client

import (
	"crypto/sha256"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestExternalAttachmentMerge(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cli")
	script := `#!/bin/sh
case "$1" in
export) echo '<KeePassFile><Root><Group><UUID>root</UUID><Entry><UUID>e</UUID><String><Key>Title</Key><Value>Site</Value></String><Binary><Key>f</Key><Value Ref="0"/></Binary></Entry></Group></Root></KeePassFile>' ;;
attachment-export) [ "$5" = /Site ] && [ "$6" = f ] || exit 1
 printf '%s' "$4" > "$7" ;;
*) exit 2 ;;
esac
`
	if err := os.WriteFile(path, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, job := range []string{"merge", "db-edit"} {
		c := Client{ctx: t.Context(), path: path, job: job, scratch: filepath.Join(t.TempDir(), "out")}
		snapshot := func(db string) *tree {
			tr, err := c.snapshot(db, "")
			if err != nil {
				t.Fatal(err)
			}
			return tr
		}
		a, b := snapshot("AAAA"), snapshot("BBBB")
		if sameVisible(a, b) || !sameVisible(b, snapshot("BBBB")) || merged(a, b, snapshot("CCCC")) || !merged(a, b, b) {
			t.Errorf("%s ignored attachment data", job)
		}
	}
}

func TestRecycledAttachments(t *testing.T) {
	dir := t.TempDir()
	cli, db := filepath.Join(dir, "cli"), filepath.Join(dir, "db")
	script := `#!/bin/sh
case "$1" in
export)
 read -r title < "$5"
 echo "<KeePassFile><Root><Group><UUID>root</UUID><Group><Name>Recycle Bin</Name><UUID>bin</UUID>"
 for id in first second; do
 echo "<Entry><UUID>$id</UUID><String><Key>Title</Key><Value>$title</Value></String><Binary><Key>f</Key><Value Ref=\"0\"/></Binary></Entry>"
 title=Same
 done
 echo '</Group></Group></Root></KeePassFile>' ;;
edit)
 [ "$6" = '/Recycle Bin/Same' ] || exit 1
 echo "$3" > "$5" ;;
attachment-export)
 [ "$5" = '/Recycle Bin/Same' ] || exit 1
 read -r title < "$4"
 if [ "$title" = Same ]; then echo first > "$7"; else echo second > "$7"; fi ;;
*) exit 2 ;;
esac
`
	write := func(path, value string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(value), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	write(db, "Same\n")
	write(cli, script)
	c := Client{ctx: t.Context(), path: cli, scratch: filepath.Join(dir, "out")}
	for _, job := range []string{"merge", "db-edit"} {
		c.job = job
		tr, err := c.snapshot(db, "")
		if err != nil {
			t.Fatal(err)
		}
		for _, id := range []string{"first", "second"} {
			want := sha256.Sum256([]byte(id + "\n"))
			if tr.Visible[id]["Binary/f"] != string(want[:]) {
				t.Fatalf("%s: wrong bytes for %s", job, id)
			}
		}
		if b, err := os.ReadFile(db); err != nil || string(b) != "Same\n" {
			t.Fatal("modified original")
		}
	}
	write(cli, strings.Replace(script, "echo second", "exit 1; echo second", 1))
	if _, err := c.snapshot(db, ""); err == nil {
		t.Fatal("ignored failed export")
	}
	write(cli, strings.Replace(script, "echo \"$3\"", "echo Same", 1))
	if _, err := c.snapshot(db, ""); err == nil {
		t.Fatal("accepted failed rename")
	}
	c.job = "mv"
	write(cli, strings.Replace(script, "attachment-export)", "attachment-export) exit 1", 1))
	if _, err := c.snapshot(db, ""); err != nil {
		t.Fatal(err)
	}
}
