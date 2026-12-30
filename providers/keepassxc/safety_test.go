package keepassxc

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestBadInputs(t *testing.T) {
	c, _ := fixture(t)
	dir := filepath.Dir(c.Args[0])
	file := c.Flags["password-file"]
	fake(t, "exit 99")
	refuse := func(code contract.Code) {
		t.Helper()
		providertest.Refuses(t, Provider, c, contract.Verdict{Lead: code, Exit: 2}, dir)
	}
	for _, v := range []string{"", "a\nb", strings.Repeat("a", 4097), "a\x00", "\xff", "sample"} {
		if err := os.WriteFile(file, []byte(v), 0o600); err != nil {
			t.Fatal(err)
		}
		if v != "sample" {
			refuse(contract.UsageInvalid)
		}
	}
	c.Args[0] = file
	refuse(contract.UsageInvalid)
	c.Args[0] = dir + "/out"
	c.Flags["password-file"] = dir
	refuse(contract.UsageInvalid)
	fifo := filepath.Join(t.TempDir(), "pipe")
	if err := syscall.Mkfifo(fifo, 0o600); err != nil {
		t.Fatal(err)
	}
	c.Flags["password-file"] = fifo
	refuse(contract.UsageInvalid)
	c.Flags["password-file"] = file
	c.Path = "keepassxc import"
	c.Args = []string{dir + "/input", dir + "/out"}
	const head = "<KeePassFile><Root><Group><UUID>g</UUID>"
	const end = "</Group></Root></KeePassFile>"
	for _, v := range []string{"bad", head, head + end + "junk</KeePassFile>", head + end + head + end} {
		if err := os.WriteFile(c.Args[0], []byte(v), 0o600); err != nil {
			t.Fatal(err)
		}
		refuse(contract.UsageInvalid)
	}
	if err := os.WriteFile(c.Args[0], []byte(head+`<Entry><UUID>e</UUID><Binary><Value Ref="0"/></Binary></Entry>`+end), 0o600); err != nil {
		t.Fatal(err)
	}
	refuse("KEEPASSXC_INCOMPLETE_XML")
}

func TestBinaryAttachment(t *testing.T) {
	c, r := fixture(t)
	out := c.Args[0]
	db := writeValidDB(t, filepath.Join(filepath.Dir(out), "base.kdbx"))
	c.Path = "keepassxc attachment-export"
	c.Args = []string{db, "e", "n", out}
	fake(t, `[ "$2" = -- ] || exit 1; : > "$6"`)
	if got := r.Decide(handle(t.Context(), c)); got.Lead != "KEEPASSXC_EMPTY_ATTACHMENT" || got.Exit != 2 {
		t.Fatal(got)
	}
	fake(t, `[ "$2" = -- ] || exit 1; printf '\000\377\200\012\015' > "$6"`)
	if got := r.Decide(handle(t.Context(), c)); got.Exit != 0 {
		t.Fatal(got)
	}
	if b, err := os.ReadFile(out); err != nil || !bytes.Equal(b, []byte{0, 255, 128, 10, 13}) {
		t.Fatal(b, err)
	}
}

func TestInvalidCreationPaths(t *testing.T) {
	for _, job := range []string{"add", "mkdir"} {
		for _, path := range []string{"Work/", "Work//New"} {
			t.Run(job+path, func(t *testing.T) {
				c, _ := fixture(t)
				fake(t, "exit 99")
				db := writeValidDB(t, filepath.Join(filepath.Dir(c.Args[0]), "base.kdbx"))
				c.Path = "keepassxc " + job
				c.Args = []string{db, path, c.Args[0]}
				providertest.Refuses(t, Provider, c, contract.Verdict{Lead: contract.UsageInvalid, Exit: 2}, filepath.Dir(c.Args[2]))
			})
		}
	}
}
