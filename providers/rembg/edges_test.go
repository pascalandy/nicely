package rembg

import (
	"bytes"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestStillImages(t *testing.T) {
	frame := image.NewPaletted(image.Rect(0, 0, 3, 2), color.Palette{color.Black, color.White})
	var jpg, still, animated bytes.Buffer
	if err := jpeg.Encode(&jpg, frame, nil); err != nil {
		t.Fatal(err)
	}
	if err := gif.Encode(&still, frame, nil); err != nil {
		t.Fatal(err)
	}
	if err := gif.EncodeAll(&animated, &gif.GIF{Image: []*image.Paletted{frame, frame}, Delay: []int{1, 1}}); err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string][]byte{"jpg": jpg.Bytes(), "gif": still.Bytes(), "png": source(t, 3)} {
		t.Run(name, func(t *testing.T) {
			c := fixture(t)
			write(t, c.Args[0], data)
			tool(t, save, source(t, 3))
			checkPublication(t, c)
			refuseImage(t, data[:len(data)-1])
			refuseImage(t, data[:10])
			if name == "png" || name == "gif" {
				refuseImage(t, append(data, 0))
			}
		})
	}
	refuseImage(t, animated.Bytes())
	refuseImage(t, animated.Bytes()[:animated.Len()-4])
}

func TestAnimatedPNG(t *testing.T) {
	data, err := os.ReadFile("testdata/animated.png")
	if err != nil {
		t.Fatal(err)
	}
	// A regular PNG decoder accepts the first frame of this two-frame image.
	if _, err := png.Decode(bytes.NewReader(data)); err != nil {
		t.Fatal(err)
	}
	refuseImage(t, data)
}

func refuseImage(t *testing.T, data []byte) {
	t.Helper()
	c := fixture(t)
	write(t, c.Args[0], data)
	tool(t, save, source(t, 3))
	providertest.Refuses(t, Provider, c, contract.Verdict{Lead: contract.UsageInvalid, Exit: contract.ExitUsage}, filepath.Dir(c.Args[0]))
}

func checkPublication(t *testing.T, c provider.Call) {
	t.Helper()
	for _, dry := range []string{"true", "false"} {
		c.Flags["dry-run"] = dry
		out := run(t.Context(), c)
		if registry(t).Decide(out).Exit != 0 {
			t.Fatalf("%+v", out)
		}
		got, err := os.ReadFile(c.Args[1])
		if dry == "true" && !os.IsNotExist(err) || dry == "false" && !bytes.Equal(got, source(t, 3)) {
			t.Fatalf("dry=%s publication %v", dry, err)
		}
	}
}

func TestCompetingWriter(t *testing.T) {
	c := fixture(t)
	c.Flags["force"] = "true"
	t.Setenv("OUTPUT", write(t, c.Args[1], []byte("old")))
	tool(t, "printf competing > \"$OUTPUT\"\n"+save, source(t, 3))
	v := registry(t).Decide(run(t.Context(), c))
	got, err := os.ReadFile(c.Args[1])
	if v.Lead != "REMBG_OUTPUT_CONFLICT" || v.Exit != contract.ExitRuntime || err != nil || string(got) != "competing" {
		t.Fatalf("%+v %q %v", v, got, err)
	}
}

func TestPaths(t *testing.T) {
	c := fixture(t)
	dir := filepath.Dir(c.Args[0])
	t.Chdir(dir)
	if err := os.MkdirAll("real/sub", 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("real/sub", "link"); err != nil {
		t.Fatal(err)
	}
	write(t, "real/apple.png", source(t, 3))
	tool(t, save, source(t, 3))
	for _, args := range [][]string{{"missing/../apple.png", "out.png"}, {"apple.png", "missing/../out.png"}, {"real/apple.png", "link/../apple.png"}} {
		c.Args = args
		c.Flags["force"] = "true"
		providertest.Refuses(t, Provider, c, contract.Verdict{Lead: contract.UsageInvalid, Exit: contract.ExitUsage}, dir)
	}
}

func TestLocalModelLink(t *testing.T) {
	c := fixture(t)
	t.Chdir(filepath.Dir(c.Args[0]))
	if err := os.Mkdir("models", 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(c.Flags["model"], "models/u2netp.onnx"); err != nil {
		t.Fatal(err)
	}
	real, err := filepath.EvalSymlinks(c.Flags["model"])
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("REAL", real)
	delete(c.Flags, "model")
	c.Args = []string{write(t, "-apple.png", source(t, 3)), "-out.png"}
	tool(t, `test "$U2NET_HOME/local model.onnx" = "$REAL" || exit 43
test "$5" = "{\"model_path\":\"$REAL\"}" || exit 44
test "$7" = ./-apple.png || exit 45
`+save, source(t, 3))
	old := syscall.Umask(0o077)
	defer syscall.Umask(old)
	checkPublication(t, c)
	info, err := os.Stat(c.Args[1])
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("%v %v", info, err)
	}
}
