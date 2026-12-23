package client

import (
	"bytes"
	"context"
	"fmt"
	"image/jpeg"
	"image/png"
	"io"
	"slices"
	"strconv"

	"github.com/pascalandy/nicely/sdk/provider"
)

// RenderFormat is the image format of a render. PNG is the device of the job's result, and JPEG a variant.
type RenderFormat string

const (
	FormatPNG  RenderFormat = "png"
	FormatJPEG RenderFormat = "jpeg"
)

// device returns the Ghostscript device of the format.
func (f RenderFormat) device() string {
	if f == FormatJPEG {
		return "jpeg"
	}
	return "png16m"
}

// RenderRequest describes one page render or its dry run.
type RenderRequest struct {
	Input      string
	Output     string
	Format     RenderFormat
	Page       int
	Resolution int
	Force      bool
	DryRun     bool
}

// RenderResult reports a completed or planned page render.
type RenderResult struct {
	Input        string
	Output       string
	Format       RenderFormat
	Page         int
	Resolution   int
	Width        int
	Height       int
	BytesWritten int64
	Overwrite    bool
	DryRun       bool
}

// pngEnd is the IEND chunk of a PNG, with its CRC, which ends every complete PNG file.
var pngEnd = []byte{0, 0, 0, 0, 'I', 'E', 'N', 'D', 0xAE, 0x42, 0x60, 0x82}

// Render validates inputs, checks destination rules, and renders one page into output via FileOutput.
func (c Client) Render(ctx context.Context, call provider.Call, req RenderRequest) (RenderResult, error) {
	if err := c.checkPrereq(ctx, call); err != nil {
		return RenderResult{}, err
	}
	if err := checkRenderRange(req.Page, req.Resolution); err != nil {
		return RenderResult{}, err
	}
	if req.Format != FormatPNG && req.Format != FormatJPEG {
		return RenderResult{}, &UsageError{HintKey: "format", MsgKey: "unsupported_format", Value: string(req.Format), Detail: "unsupported format: " + string(req.Format)}
	}
	out, overwrite, err := checkWriteTarget(req.Input, req.Output, req.Force)
	if err != nil {
		return RenderResult{}, err
	}
	result := RenderResult{
		Input: req.Input, Output: req.Output, Format: req.Format, Page: req.Page,
		Resolution: req.Resolution, Overwrite: overwrite, DryRun: req.DryRun,
	}
	if req.DryRun {
		return result, nil
	}
	base := slices.Concat(baseArgs, []string{
		"-sDEVICE=" + req.Format.device(),
		"-r" + strconv.Itoa(req.Resolution),
		"-dFirstPage=" + strconv.Itoa(req.Page),
		"-dLastPage=" + strconv.Itoa(req.Page),
	})
	var width, height int
	written, err := out.Publish(
		func(stagePath string) error {
			args := slices.Concat(base, []string{"-sOutputFile=" + stagePath, gsFileArg(req.Input)})
			if err := c.runGS(ctx, call, req.Input, req.Page, args); err != nil {
				return err
			}
			return checkStaged(stagePath, req.Output, nil)
		},
		func(r io.Reader) error {
			w, h, verr := verifyImage(r, req.Format)
			if verr != nil {
				return &OutputInvalidError{Path: req.Output, Detail: verr.Error()}
			}
			width, height = w, h
			return nil
		},
	)
	if err != nil {
		if isClientError(err) {
			return RenderResult{}, err
		}
		return RenderResult{}, mapPublishError(req.Output, err)
	}
	result.Width, result.Height = width, height
	result.BytesWritten = written
	return result, nil
}

// verifyImage decodes the whole image and checks its end marker, so a truncated file never publishes.
// It consumes every byte and returns the size of the decoded page.
func verifyImage(r io.Reader, format RenderFormat) (int, int, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return 0, 0, err
	}
	switch format {
	case FormatPNG:
		if !bytes.HasSuffix(data, pngEnd) {
			return 0, 0, fmt.Errorf("PNG lacks its IEND chunk")
		}
		img, err := png.Decode(bytes.NewReader(data))
		if err != nil {
			return 0, 0, err
		}
		b := img.Bounds()
		return b.Dx(), b.Dy(), nil
	case FormatJPEG:
		if !bytes.HasSuffix(data, []byte{0xFF, 0xD9}) {
			return 0, 0, fmt.Errorf("JPEG lacks its end-of-image marker")
		}
		img, err := jpeg.Decode(bytes.NewReader(data))
		if err != nil {
			return 0, 0, err
		}
		b := img.Bounds()
		return b.Dx(), b.Dy(), nil
	default:
		return 0, 0, fmt.Errorf("unsupported format: %s", format)
	}
}
