package client

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
)

// sidecarTypes are the metadata files that ExifTool can create, with the type that it reads back.
var sidecarTypes = map[string][]string{
	".xmp": {"XMP"}, ".exif": {"EXIF"}, ".exv": {"EXV"}, ".mie": {"MIE"}, ".icc": {"ICC"}, ".icm": {"ICC"}, ".vrd": {"VRD"},
}

// Sidecar writes the metadata of a file into a new metadata file.
func (c Client) Sidecar(ctx context.Context, call provider.Call, input string, t Target) (Written, error) {
	return c.create(ctx, call, job{input: input, args: fixed()}, t)
}

// Create writes a new metadata file from tags alone.
func (c Client) Create(ctx context.Context, call provider.Call, assign []string, t Target) (Written, error) {
	if len(assign) == 0 {
		return Written{}, usage("no_assignment", t.Output)
	}
	args, _, err := Change{Assign: assign}.args()
	if err != nil {
		return Written{}, err
	}
	return c.create(ctx, call, job{args: args, strict: true}, t)
}

func (c Client) create(ctx context.Context, call provider.Call, j job, t Target) (Written, error) {
	var inputs []string
	if j.input != "" {
		inputs = []string{j.input}
		if err := checkInput(j.input); err != nil {
			return Written{}, err
		}
	}
	ext := strings.ToLower(filepath.Ext(t.Output))
	types, ok := sidecarTypes[ext]
	if !ok {
		return Written{}, usage("sidecar", t.Output)
	}
	out, overwrite, err := checkOutput(t, inputs...)
	result := Written{Output: t.Output, Overwrite: overwrite}
	if err != nil {
		return result, err
	}
	result.Bytes, err = publish(t, out, t.Output, func(stage string) error {
		if j.input != "" {
			if _, err := c.whole(ctx, call, j.input); err != nil {
				return err
			}
		}
		ended, err := c.stage(ctx, call, j, stage, ext)
		if err != nil {
			return err
		}
		if result.Warnings, err = j.judge(ended); err != nil {
			return err
		}
		made, err := c.sign(ctx, call, t.Output, stage)
		if err != nil || !slices.Contains(types, made.kind) {
			return runtimeError(t.Output)
		}
		return nil
	})
	return result, err
}

// Rename copies a file into a folder, under a name made from one of its dates.
func (c Client) Rename(ctx context.Context, call provider.Call, input, folder, tag, layout string, t Target) (Written, error) {
	if err := checkWriteTag(tag); err != nil {
		return Written{}, err
	}
	if !strings.Contains(layout, "%") || strings.ContainsAny(layout, "/\x00\n") {
		return Written{}, usage("name_format", layout)
	}
	if err := checkInput(input); err != nil {
		return Written{}, err
	}
	name, err := c.text(ctx, call, input, "-d", layout, "-p", "${"+tag+"}\n", "--", platform.FileArg(input))
	if err != nil {
		return Written{}, err
	}
	base := strings.TrimSpace(string(name))
	if base == "" {
		// A cut photo can lose its date, so tell the damage first.
		if _, err := c.whole(ctx, call, input); err != nil {
			return Written{}, err
		}
		return Written{}, tagNotFound(tag)
	}
	if strings.ContainsAny(base, "/\x00\n") || strings.HasPrefix(base, ".") {
		return Written{}, usage("name_format", base)
	}
	t.Output = strings.TrimSuffix(folder, "/") + "/" + base + strings.ToLower(filepath.Ext(input))
	out, overwrite, err := checkOutput(t, input)
	result := Written{Output: t.Output, Overwrite: overwrite}
	if err != nil {
		return result, err
	}
	result.Bytes, err = publish(t, out, input, func(stage string) error {
		if _, err := c.whole(ctx, call, input); err != nil {
			return err
		}
		s, done, err := newScratch()
		if err != nil {
			return err
		}
		defer done()
		out, err := s.link("out", filepath.Dir(stage))
		if err != nil {
			return err
		}
		link, err := s.link("in"+extension(input), input)
		if err != nil {
			return err
		}
		if _, err := c.text(ctx, call, input, "-FileName="+out+"/renamed", "-o", out+"/", "--", link); err != nil {
			return err
		}
		// stagedreplace: Move the privately renamed copy to the verification stage.
		if os.Rename(filepath.Join(filepath.Dir(stage), "renamed"), stage) != nil || !sameBytes(input, stage) {
			return runtimeError(input)
		}
		return nil
	})
	result.Verified = err == nil
	return result, err
}

// Restore writes the original that ExifTool kept beside an edited file as FILE_original.
// It works on private copies, so the edited file and its backup stay.
func (c Client) Restore(ctx context.Context, call provider.Call, input string, t Target) (Written, error) {
	backup := input + "_original"
	for _, path := range []string{input, backup} {
		if err := checkInput(path); err != nil {
			return Written{}, err
		}
	}
	out, overwrite, err := checkOutput(t, input, backup)
	result := Written{Output: t.Output, Overwrite: overwrite}
	if err != nil {
		return result, err
	}
	result.Bytes, err = publish(t, out, input, func(stage string) error {
		if _, err := c.whole(ctx, call, backup); err != nil {
			return err
		}
		edited := filepath.Join(filepath.Dir(stage), "edited"+extension(input))
		if copyFile(input, edited) != nil || copyFile(backup, edited+"_original") != nil {
			return runtimeError(input)
		}
		// The path is relative to no pattern: ExifTool reads FILE as it is.
		if _, err := c.text(ctx, call, input, "-restore_original", "--", platform.FileArg(edited)); err != nil {
			return err
		}
		// stagedreplace: The edited copy and destination are private staging files.
		if os.Rename(edited, stage) != nil || !sameBytes(backup, stage) {
			return runtimeError(input)
		}
		return nil
	})
	result.Verified = err == nil
	return result, err
}

func copyFile(from, to string) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()
	out, err := os.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	if closeErr := out.Close(); err == nil {
		err = closeErr
	}
	return err
}

func sameBytes(first, second string) bool {
	var sums [2][]byte
	for i, path := range []string{first, second} {
		f, err := os.Open(path)
		if err != nil {
			return false
		}
		sum, err := digest(f)
		_ = f.Close()
		if err != nil {
			return false
		}
		sums[i] = sum[:]
	}
	return bytes.Equal(sums[0], sums[1])
}
