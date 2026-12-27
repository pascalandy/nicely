package darktablecli

import (
	"bytes"
	"compress/zlib"
	"context"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/jpeg"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/providertest"
)

const save = `echo "[empty history stack]"
echo "[export_job] exported to $2"
/bin/cat "$MADE" > "$2"`

func rendered(t *testing.T) []byte {
	raw := source(t, 3)
	profile := []byte("iCCPsRGB\x00\x00")
	icc := append(make([]byte, 128), []byte("sRGB\x00")...)
	binary.BigEndian.PutUint32(icc, uint32(len(icc)))
	copy(icc[36:], "acsp")
	var packed bytes.Buffer
	z := zlib.NewWriter(&packed)
	if _, err := z.Write(icc); err != nil {
		t.Fatal(err)
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	profile = append(profile, packed.Bytes()...)
	b := bytes.NewBuffer(nil)
	b.Write(raw[:33])
	b.Write(binary.BigEndian.AppendUint32(nil, uint32(len(profile)-4)))
	b.Write(profile)
	b.Write(binary.BigEndian.AppendUint32(nil, crc32.ChecksumIEEE(profile)))
	b.Write(raw[33:])
	return b.Bytes()
}

func TestRefusals(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	raw := source(t, 3)
	write(t, "-in.png", raw)
	write(t, "cut.png", raw[:len(raw)-1])
	var b bytes.Buffer
	if err := jpeg.Encode(&b, image.NewRGBA(image.Rect(0, 0, 4, 3)), nil); err != nil {
		t.Fatal(err)
	}
	write(t, "cut.jpg", b.Bytes()[:b.Len()-1])
	write(t, "cut.tif", []byte("II*"))
	write(t, "bad.xmp", []byte("<xmp/>"))
	tool(t, save, raw)
	bad := contract.Verdict{Lead: contract.UsageInvalid, Exit: contract.ExitUsage}
	providertest.Refuses(t, Provider, call(t, nil, "-in.png", "out.bmp"), bad, dir)
	for _, name := range []string{"missing/../-in.png", "cut.png", "cut.jpg", "cut.tif"} {
		providertest.Refuses(t, Provider, call(t, nil, name, "out.png"), bad, dir)
	}
	for _, flags := range []map[string]string{{"width": "0"}, {"width": "65536"}, {"height": "65536"}, {"height": "-1"}, {"icc-type": "FILE"}, {"xmp": "bad.xmp"}} {
		providertest.Refuses(t, Provider, call(t, flags, "-in.png", "out.png"), bad, dir)
	}
	providertest.Refuses(t, Provider, call(t, map[string]string{"force": "true"}, "-in.png", "-in.png"), bad, dir)
	write(t, "old.png", raw)
	providertest.Refuses(t, Provider, call(t, nil, "-in.png", "old.png"), contract.Verdict{Lead: contract.ConfirmationRequired, Exit: contract.ExitUsage}, dir)
	tool(t, "", nil)
	providertest.Refuses(t, Provider, call(t, nil, "-in.png", "out.png"), contract.Verdict{Lead: contract.PrereqMissing, Exit: 78}, dir)
}

func TestPublish(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.MkdirAll("real/deep", 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("real/deep", "link"); err != nil {
		t.Fatal(err)
	}
	write(t, "real/in.png", source(t, 3))
	made := rendered(t)
	tool(t, save, made)
	old := syscall.Umask(0o077)
	defer syscall.Umask(old)
	for _, dry := range []string{"true", "false"} {
		c := call(t, map[string]string{"dry-run": dry}, "link/../in.png", "-out.png")
		var text bytes.Buffer
		c.Stdout, c.JSON = &text, false
		if v, _ := run(t, c); v.Exit != 0 || !strings.Contains(text.String(), "-out.png") {
			t.Fatalf("%+v %q", v, text.String())
		}
	}
	got, err := os.ReadFile("-out.png")
	if err != nil || !bytes.Equal(got, made) {
		t.Fatal("wrong export", err)
	}
	if st, err := os.Stat("-out.png"); err != nil || st.Mode().Perm() != 0o600 {
		t.Fatal(st, err)
	}
}

func TestCompetingWriter(t *testing.T) {
	t.Chdir(t.TempDir())
	write(t, "in.png", source(t, 3))
	for _, force := range []string{"false", "true"} {
		if force == "true" {
			write(t, "out.png", []byte("original"))
		}
		tool(t, "echo other > out.png\n"+save, rendered(t))
		v, _ := run(t, call(t, map[string]string{"force": force}, "in.png", "out.png"))
		data, _ := os.ReadFile("out.png")
		if v.Lead != "DARKTABLECLI_OUTPUT_CONFLICT" || v.Exit != 1 || string(data) != "other\n" {
			t.Fatal(v, string(data))
		}
	}
}

func TestDamagedExport(t *testing.T) {
	t.Chdir(t.TempDir())
	write(t, "in.png", source(t, 3))
	made := rendered(t)
	for _, script := range []string{save, "exit 9"} {
		tool(t, script, made[:len(made)-1])
		v, _ := run(t, call(t, nil, "in.png", "out.png"))
		files, _ := os.ReadDir(".")
		if v.Lead != contract.Runtime || v.Exit != 1 || len(files) != 1 {
			t.Fatal(v, files)
		}
	}
}

func TestCancels(t *testing.T) {
	dir := t.TempDir()
	in, marker := write(t, filepath.Join(dir, "in.png"), source(t, 3)), filepath.Join(dir, "started")
	tool(t, ": > '"+marker+"'\nexec /bin/sleep 10\n", nil)
	for signal, want := range map[syscall.Signal]contract.Verdict{
		syscall.SIGINT:  {Lead: contract.Interrupted, Exit: contract.ExitInterrupted},
		syscall.SIGTERM: {Lead: contract.Terminated, Exit: contract.ExitTerminated},
	} {
		_ = os.Remove(marker)
		providertest.Cancels(t, registry(t), providertest.CancelCase{Marker: marker, Signal: signal, Want: want, Paths: []string{in}}, func(ctx context.Context) contract.Outcome {
			return export(ctx, call(t, nil, in, filepath.Join(dir, "out.png")))
		})
	}
}

func TestForceJPEGInput(t *testing.T) {
	t.Chdir(t.TempDir())
	var photo bytes.Buffer
	if err := jpeg.Encode(&photo, image.NewRGBA(image.Rect(0, 0, 4, 3)), nil); err != nil {
		t.Fatal(err)
	}
	write(t, "photo.JPEG", photo.Bytes())
	write(t, "photo.JPEG.xmp", []byte("ignored"))
	write(t, "existing.PNG", []byte("old"))
	made := rendered(t)
	tool(t, "test ! -e \"$1.xmp\" && test \"${2##*/}\" = export.png || exit 1\n"+save, made)
	v, _ := run(t, call(t, map[string]string{"force": "true"}, "photo.JPEG", "existing.PNG"))
	got, err := os.ReadFile("existing.PNG")
	if v.Exit != 0 || err != nil || !bytes.Equal(got, made) {
		t.Fatal(v, err)
	}
}
