package imsg

import (
	"bytes"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/providers/imsg/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/providertest"
)

const walBase = "SQLite format 3\x00\x02\x00\x02\x02"

// Fixed checksums for a commit to page 2 with a zero-filled 512-byte page.
func testWAL(t *testing.T, big bool) string {
	t.Helper()
	header := "377f0682002de21800000200000000010000000a00000014dfcb0313aca4dab8"
	sum := "df637ace87b13cdd"
	if big {
		header = "377f0683002de21800000200000000010000000a000000141604cae2bcdda4b0"
		sum = "4e7039a276cd46b0"
	}
	raw, err := hex.DecodeString(header + "00000002000000020000000a00000014" + sum)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw) + strings.Repeat("\x00", 512)
}

const checkpoint = `#!/bin/sh
if [ "$1" = --version ]; then echo 3.55.0; exit; fi
if [ "$2" = -safe ]; then
 [ "${5##*/}" = chat.db ] || exit 1
 echo '0|0|0'; echo delete
else
 echo ok; echo 20
fi
`

func TestWALRefusals(t *testing.T) {
	wal := testWAL(t, false)
	for name, offset := range map[string]int{"magic": 0, "version": 5, "pageSize": 10, "headerChecksum": 24, "salt": 47, "frameChecksum": 48, "page": 560, "partial": -1, "junk": -2, "baseSize": -3, "secondFrame": -4, "falseRestart": -5} {
		t.Run(name, func(t *testing.T) {
			call := setup(t, `echo '{"ok":true}'`)
			path := call.Flags["db"]
			write(t, os.Getenv("PATH")+"/sqlite3", checkpoint)
			raw := []byte(wal)
			base := walBase
			switch offset {
			case -1:
				raw = raw[:len(raw)-10]
			case -2:
				raw = bytes.Repeat([]byte{255}, 64)
			case -3:
				base = walBase[:16] + "\x04" + walBase[17:]
			case -5:
				raw = append(raw, wal[32:]...)
				raw[len(wal)+11] = 9
			case -4:
				raw = append(raw, wal[32:]...)
			default:
				raw[offset] ^= 1
			}
			write(t, path, base)
			write(t, path+"-wal", string(raw))
			providertest.Refuses(t, Provider, call, contract.Verdict{Lead: "IMSG_CORRUPT", Exit: 2}, filepath.Dir(path))
		})
	}
}

func TestSnapshotModes(t *testing.T) {
	for _, mode := range []string{"closed", "bigEndian", "reused", "journal", "busy"} {
		t.Run(mode, func(t *testing.T) {
			call := setup(t, `echo '{"ok":true}'`)
			path := call.Flags["db"]
			write(t, path, walBase)
			script := checkpoint
			switch mode {
			case "journal":
				write(t, path+"-journal", "pending")
			case "busy":
				script = strings.Replace(script, "0|0|0", "1|2|0", 1)
			case "bigEndian":
				write(t, path+"-wal", testWAL(t, true))
			case "reused":
				wal := testWAL(t, false)
				old := []byte(wal[32:])
				old[11] = 9
				old[15] = 19
				write(t, path+"-wal", wal+string(old))
			case "closed":
				script = strings.Replace(script, "echo '0|0|0'", `[ ! -e "$5-wal" ] || exit 1
 : > "$5.checked"
 echo '0|0|0'`, 1)
				script = strings.Replace(script, "echo ok", `[ -f "$6.checked" ] || exit 1
 echo ok`, 1)
			}
			write(t, os.Getenv("PATH")+"/sqlite3", script)
			if mode == "journal" || mode == "busy" {
				providertest.Refuses(t, Provider, call, contract.Verdict{Lead: "IMSG_SIDECAR", Exit: 2}, filepath.Dir(path))
				return
			}
			call.Stdout = &bytes.Buffer{}
			out := read(t.Context(), call)
			if data, ok := out.Data.(fields); !ok || data["readable"] != true {
				t.Fatal(out)
			}
		})
	}
}

// imsg reports the orphan in search but excludes it from its own totals.
func TestOrphanStats(t *testing.T) {
	call := setup(t, `case "$1" in
database-check) echo '{"ok":true}' ;;
search) echo '{"id":4,"chat_id":0,"sender":"ana@example.com","text":"orphan","is_from_me":false,"created_at":"2025-09-19T18:40:00Z"}' ;;
stats) echo '{"chats":[],"dates":[],"senders":[],"services":[],"time_zone":"GMT","total_messages":0,"sent_messages":0,"received_messages":0}' ;;
*) exit 1 ;;
esac`)
	call.Stdout = &bytes.Buffer{}
	call.Flags["query"] = "orphan"
	call.Path = "imsg search"
	search := read(t.Context(), call)
	if data, ok := search.Data.(fields); !ok || data["count"] != 1 || data["messages"].([]client.Message)[0].ChatID != 0 {
		t.Fatal(search)
	}
	call.Path = "imsg stats"
	stats := read(t.Context(), call)
	data, ok := stats.Data.(fields)
	if !ok || data["total_messages"] != int64(0) || data["sent_messages"] != int64(0) || data["received_messages"] != int64(0) {
		t.Fatal(stats)
	}
}
