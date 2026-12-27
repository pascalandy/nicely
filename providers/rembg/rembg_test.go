package rembg

import (
	"bytes"
	"context"
	"image"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestProvider(t *testing.T) {
	if err := provider.Check(Provider); err != nil {
		t.Fatal(err)
	}
}

func fixture(t *testing.T) provider.Call {
	dir := t.TempDir()
	in := write(t, filepath.Join(dir, "apple.png"), source(t, 3))
	model := write(t, filepath.Join(dir, "local model.onnx"), []byte("weights"))
	return provider.Call{Path: "rembg remove", Args: []string{in, filepath.Join(dir, "out.png")}, Flags: map[string]string{"model": model}, Printer: printer(t)}
}

func TestRefusals(t *testing.T) {
	for _, name := range []string{"missing.onnx", "withoutbg", "atlascloud", "program", "input", "alias", "model-alias", "occupied"} {
		t.Run(name, func(t *testing.T) {
			c := fixture(t)
			tool(t, "exit 92", nil)
			want := contract.Verdict{Lead: contract.UsageInvalid, Exit: contract.ExitUsage}
			switch name {
			case "withoutbg", "atlascloud":
				c.Flags["model"] = name
			case "missing.onnx":
				c.Flags["model"] = filepath.Join(filepath.Dir(c.Args[0]), name)
			case "program":
				t.Setenv("PATH", t.TempDir())
				want = contract.Verdict{Lead: contract.PrereqMissing, Exit: contract.ExitHuman}
			case "input":
				write(t, c.Args[0], []byte("invalid"))
			case "alias":
				c.Args[1] = c.Args[0]
				c.Flags["force"] = "true"
			case "model-alias":
				c.Args[1] = c.Flags["model"]
				c.Flags["force"] = "true"
			case "occupied":
				write(t, c.Args[1], []byte("keep"))
				want.Lead = contract.ConfirmationRequired
			}
			providertest.Refuses(t, Provider, c, want, filepath.Dir(c.Args[0]))
		})
	}
}

const save = `test "$3" = u2net_custom || exit 42
for last; do :; done
/bin/cat "$MADE" > "$last"
`

func TestPublication(t *testing.T) {
	for _, path := range []string{"rembg remove", "rembg mask", "rembg fine"} {
		t.Run(path, func(t *testing.T) {
			c := fixture(t)
			c.Path = path
			raw := source(t, 3)
			if path == "rembg mask" {
				raw = encode(t, image.NewGray(image.Rect(0, 0, 3, 2)))
			}
			tool(t, save, raw)
			var text bytes.Buffer
			c.Stdout = &text
			for _, dry := range []string{"true", "false"} {
				c.Flags["dry-run"] = dry
				text.Reset()
				out := run(t.Context(), c)
				if registry(t).Decide(out).Exit != 0 || text.Len() == 0 {
					t.Fatalf("%+v %q", out, text.String())
				}
				got, err := os.ReadFile(c.Args[1])
				if dry == "true" && !os.IsNotExist(err) || dry == "false" && !bytes.Equal(got, raw) {
					t.Fatalf("publication %v", err)
				}
			}
		})
	}
}

func TestBadResultPreservesOutput(t *testing.T) {
	raw := source(t, 3)
	for _, bad := range [][]byte{raw[:30], append(raw, 1), source(t, 4), encode(t, image.NewGray(image.Rect(0, 0, 3, 2)))} {
		c := fixture(t)
		c.Flags["force"] = "true"
		write(t, c.Args[1], []byte("keep"))
		tool(t, save, bad)
		v := registry(t).Decide(run(t.Context(), c))
		got, err := os.ReadFile(c.Args[1])
		if err != nil || string(got) != "keep" || v.Lead != contract.Runtime {
			t.Fatalf("%v %v", err, v)
		}
	}
}

func TestCancels(t *testing.T) {
	c := fixture(t)
	marker := filepath.Join(t.TempDir(), "started")
	tool(t, ": > '"+marker+"'\nexec /bin/sleep 10\n", nil)
	providertest.Cancels(t, registry(t), providertest.CancelCase{Marker: marker, Signal: syscall.SIGINT, Want: contract.Verdict{Lead: contract.Interrupted, Exit: contract.ExitInterrupted}, Paths: []string{c.Args[0]}}, func(ctx context.Context) contract.Outcome { return run(ctx, c) })
}
