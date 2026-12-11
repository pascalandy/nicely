package client

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
)

func installStubs(t *testing.T, editlyBody string, withXvfb bool) string {
	t.Helper()
	bin := t.TempDir()
	writeBin := func(name, body string) {
		if err := os.WriteFile(filepath.Join(bin, name), []byte(body), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	writeBin("editly", editlyBody)
	writeBin("ffmpeg", "#!/bin/sh\necho 'ffmpeg version 6.1.1'\n")
	writeBin("ffprobe", "#!/bin/sh\necho 'ffprobe version 6.1.1'\n")
	if withXvfb {
		writeBin("xvfb-run", "#!/bin/sh\nif [ \"$1\" = \"-a\" ]; then shift; fi\nexec \"$@\"\n")
	}
	t.Setenv("PATH", bin)
	return bin
}

const okEditlyStub = `#!/bin/sh
if [ "$1" = "--version" ]; then
  echo "0.14.2"
  exit 0
fi
out=""
for arg in "$@"; do
  case "$arg" in
    --out=*) out="${arg#--out=}" ;;
  esac
done
if [ -n "$out" ]; then
  printf 'STUBVIDEO' > "$out"
fi
echo "250x250 15fps"
echo "Done. Output file can be found at:"
echo "$out"
`

func TestComposeAndRenderOfflineStub(t *testing.T) {
	installStubs(t, okEditlyStub, true)
	t.Setenv("DISPLAY", ":0")
	dir := t.TempDir()
	img := filepath.Join(dir, "img.png")
	if err := os.WriteFile(img, []byte("png"), 0o600); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "out.mp4")

	res, err := NewDirect().Compose(t.Context(), ComposeReq{
		Clips:  []string{img, "title:Hello"},
		Output: out,
		Common: CommonOpts{Fast: true, Verbose: true},
	})
	if err != nil {
		t.Fatalf("Compose failed: %v", err)
	}
	if res.Output != out || res.Format != "mp4" || res.Width != 250 || res.Height != 250 || res.FPS != 15 || res.SizeBytes != 9 {
		t.Fatalf("unexpected result: %#v", res)
	}

	specPath := filepath.Join(dir, "edit.json5")
	specBody := "{ clips: [{ duration: 1, layers: [{ type: 'image', path: '" + img + "' }] }] }"
	if err := os.WriteFile(specPath, []byte(specBody), 0o600); err != nil {
		t.Fatal(err)
	}
	gifOut := filepath.Join(dir, "anim.gif")
	gifRes, err := NewDirect().Render(t.Context(), RenderReq{
		SpecPath: specPath,
		Output:   gifOut,
		Common:   CommonOpts{TransitionName: "fade"},
	})
	if err != nil {
		t.Fatalf("Render failed: %v", err)
	}
	if gifRes.Format != "gif" || gifRes.SizeBytes != 9 {
		t.Fatalf("unexpected gif result: %#v", gifRes)
	}
}

func TestHeadlessLinuxRequiresAndUsesXvfb(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("linux-only headless display wrapper test")
	}
	t.Setenv("DISPLAY", "")
	dir := t.TempDir()
	out := filepath.Join(dir, "headless.mp4")

	installStubs(t, okEditlyStub, false)
	_, err := NewDirect().Compose(t.Context(), ComposeReq{Clips: []string{"title:NoXvfb"}, Output: out})
	assertCode(t, err, string(contract.PrereqMissing))

	installStubs(t, okEditlyStub, true)
	res, err := NewDirect().Compose(t.Context(), ComposeReq{Clips: []string{"title:WithXvfb"}, Output: out})
	if err != nil {
		t.Fatalf("headless Compose with xvfb-run failed: %v", err)
	}
	if res.SizeBytes != 9 {
		t.Fatalf("unexpected headless size: %d", res.SizeBytes)
	}
}

func TestExitZeroWithoutOutputOrDriftedStdoutFailsSafely(t *testing.T) {
	t.Setenv("DISPLAY", ":0")
	dir := t.TempDir()
	out := filepath.Join(dir, "keep.mp4")
	if err := os.WriteFile(out, []byte("original"), 0o600); err != nil {
		t.Fatal(err)
	}

	// Exit 0 without writing staged file must not corrupt existing output.
	installStubs(t, "#!/bin/sh\nif [ \"$1\" = \"--version\" ]; then echo 0.14.2; exit 0; fi\necho '250x250 15fps'\necho 'Done. Output file can be found at:'\necho out\n", true)
	_, err := NewDirect().Compose(t.Context(), ComposeReq{Clips: []string{"title:Lie"}, Output: out})
	assertCode(t, err, string(contract.Runtime))
	got, readErr := os.ReadFile(out)
	if readErr != nil || string(got) != "original" {
		t.Fatalf("existing file was modified on failed run: %q %v", got, readErr)
	}

	// Exit 0 with drifted stdout shape must return RUNTIME.
	installStubs(t, "#!/bin/sh\nif [ \"$1\" = \"--version\" ]; then echo 0.14.2; exit 0; fi\necho 'unexpected format'\n", true)
	_, err = NewDirect().Compose(t.Context(), ComposeReq{Clips: []string{"title:Drift"}, Output: out})
	assertCode(t, err, string(contract.Runtime))
}

func TestFailedRenderCleansStagedDirAndTmpLeaks(t *testing.T) {
	t.Setenv("DISPLAY", ":0")
	outDir := t.TempDir()
	out := filepath.Join(outDir, "result.mp4")

	// Simulate editly creating editly-tmp-* beside outPath and failing before finally.
	leakStub := `#!/bin/sh
if [ "$1" = "--version" ]; then echo 0.14.2; exit 0; fi
out=""
for arg in "$@"; do
  case "$arg" in
    --out=*) out="${arg#--out=}" ;;
  esac
done
mkdir -p "$(dirname "$out")/editly-tmp-leaked"
echo "Command failed: ffmpeg audio error" >&2
exit 1
`
	installStubs(t, leakStub, true)
	_, err := NewDirect().Compose(t.Context(), ComposeReq{Clips: []string{"title:Leak"}, Output: out})
	assertCode(t, err, string(contract.Runtime))
	entries, readErr := os.ReadDir(outDir)
	if readErr != nil || len(entries) != 0 {
		t.Fatalf("staged cleanup leaked entries in output dir: %v %v", entries, readErr)
	}
}

func TestLiveClientSmoke(t *testing.T) {
	target := os.Getenv("NCLY_TEST_TARGET")
	if target == "" {
		t.Skip("set NCLY_TEST_TARGET to run live client smoke test")
	}
	dir, err := os.MkdirTemp(target, "ncly-editly-client-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	out := filepath.Join(dir, "smoke.mp4")
	dur := 1.0
	res, err := NewDirect().Compose(t.Context(), ComposeReq{
		Clips:  []string{"title:ClientSmoke"},
		Output: out,
		Common: CommonOpts{Fast: true, ClipDuration: &dur},
	})
	if err != nil {
		t.Fatalf("live client Compose failed: %v", err)
	}
	if res.Width <= 0 || res.Height <= 0 || res.FPS <= 0 || res.SizeBytes <= 0 {
		t.Fatalf("unexpected live result: %#v", res)
	}
}
