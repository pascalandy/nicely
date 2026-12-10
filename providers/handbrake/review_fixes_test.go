package handbrake

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
)

func TestDryRunRejectsDirSymlinkSourceAlias(t *testing.T) {
	fakeHandBrakePath(t)
	root := t.TempDir()
	realDir := filepath.Join(root, "real")
	subDir := filepath.Join(realDir, "sub")
	if err := os.MkdirAll(subDir, 0o700); err != nil {
		t.Fatal(err)
	}
	dirLink := filepath.Join(root, "dir-link")
	if err := os.Symlink(subDir, dirLink); err != nil {
		t.Fatal(err)
	}
	victim := filepath.Join(realDir, "victim.mkv")
	if err := os.WriteFile(victim, []byte("original"), 0o600); err != nil {
		t.Fatal(err)
	}
	aliased := dirLink + string(os.PathSeparator) + ".." + string(os.PathSeparator) + "victim.mkv"

	call := testCall(t, "encode", victim, aliased)
	call.Flags["force"] = "true"
	call.Flags["dry-run"] = "true"
	assertVerdict(t, runTestCall(t, call), contract.UsageInvalid, 2)

	queueFile := filepath.Join(root, "queue.json")
	queueJSON := `[{"Job":{"Source":{"Path":"` + victim + `"},"Destination":{"File":"` + aliased + `"}}}]`
	if err := os.WriteFile(queueFile, []byte(queueJSON), 0o600); err != nil {
		t.Fatal(err)
	}
	qCall := testCall(t, "queue run", queueFile)
	qCall.Flags["dry-run"] = "true"
	assertVerdict(t, runTestCall(t, qCall), contract.UsageInvalid, 2)
}

func TestDryRunMatchesDeterministicValidation(t *testing.T) {
	fakeHandBrakePath(t)
	dir := t.TempDir()
	in := filepath.Join(dir, "clip.mkv")
	out := filepath.Join(dir, "out.mkv")
	queueFile := filepath.Join(dir, "queue.json")
	if err := os.WriteFile(in, []byte("sample"), 0o600); err != nil {
		t.Fatal(err)
	}
	queueJSON := `[{"Job":{"Source":{"Path":"` + in + `"},"Destination":{"File":"` + out + `"}}}]`
	if err := os.WriteFile(queueFile, []byte(queueJSON), 0o600); err != nil {
		t.Fatal(err)
	}

	t.Run("queue run invalid verbose dry-run", func(t *testing.T) {
		call := testCall(t, "queue run", queueFile)
		call.Flags["handbrake-verbose"] = "3"
		call.Flags["dry-run"] = "true"
		assertVerdict(t, runTestCall(t, call), contract.UsageInvalid, 2)
	})

	t.Run("preset write blank name dry-run", func(t *testing.T) {
		call := testCall(t, "preset write", "   ", filepath.Join(dir, "blank.json"))
		call.Flags["dry-run"] = "true"
		assertVerdict(t, runTestCall(t, call), contract.UsageInvalid, 2)
	})

	t.Run("preset export blank name", func(t *testing.T) {
		call := testCall(t, "preset export", "   ")
		assertVerdict(t, runTestCall(t, call), contract.UsageInvalid, 2)
	})

	t.Run("scan invalid verbose before invoke", func(t *testing.T) {
		call := testCall(t, "scan", in)
		call.Flags["handbrake-verbose"] = "3"
		assertVerdict(t, runTestCall(t, call), contract.UsageInvalid, 2)
	})

	t.Run("preset list invalid verbose before invoke", func(t *testing.T) {
		call := testCall(t, "preset list")
		call.Flags["handbrake-verbose"] = "-1"
		assertVerdict(t, runTestCall(t, call), contract.UsageInvalid, 2)
	})

	t.Run("encoder presets invalid verbose before invoke", func(t *testing.T) {
		call := testCall(t, "encoder presets", "x264")
		call.Flags["handbrake-verbose"] = "3"
		assertVerdict(t, runTestCall(t, call), contract.UsageInvalid, 2)
	})
}
