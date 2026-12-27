package client

import (
	"encoding/binary"
	"io/fs"
	"os"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
)

func TestQuoteBoundary(t *testing.T) {
	for input, line := range map[string]int{"id,n\n3,\"Bo": 2, "a,b\n1,a\"b": 0, "a,b\n1,\"a\"\"b\"": 0, "a,b\n1,\"a\nb": 2} {
		if got := openQuote([]byte(input), ','); got != line {
			t.Fatal(input, got)
		}
	}
}

func TestSQLitePathsAndJournals(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.MkdirAll("?#%/sub", 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("?#%/sub", "link"); err != nil {
		t.Fatal(err)
	}
	h := make([]byte, 512)
	copy(h, "SQLite format 3\x00")
	binary.BigEndian.PutUint16(h[16:], 512)
	binary.BigEndian.PutUint32(h[28:], 1)
	path := "?#%/-data?#%.db"
	if err := os.WriteFile(path, h, 0o600); err != nil {
		t.Fatal(err)
	}
	uri, err := readURI("link/../-data?#%.db")
	if err != nil || !strings.Contains(uri, "/%3F%23%25/-data%3F%23%25.db?") {
		t.Fatal(uri, err)
	}
	if _, err = readURI("missing/../" + path); err == nil {
		t.Fatal("accepted missing directory")
	}
	for _, suffix := range []string{"-wal", "-journal"} {
		if err = os.WriteFile(path+suffix, []byte("pending"), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err = readURI(path); err == nil {
			t.Fatal(suffix)
		}
		if err = os.Remove(path + suffix); err != nil {
			t.Fatal(err)
		}
	}
	if err = os.Truncate(path, 511); err != nil {
		t.Fatal(err)
	}
	if _, err = readURI(path); err == nil {
		t.Fatal("accepted truncated page")
	}
}

func TestPublicationErrors(t *testing.T) {
	for err, want := range map[error]contract.Code{fs.ErrExist: contract.ConfirmationRequired, platform.ErrOutputChanged: "CSVKIT_OUTPUT_CONFLICT"} {
		got := publicationError(provider.Call{}, err)
		if got.Errors[0].Code != want {
			t.Fatal(got)
		}
	}
}
