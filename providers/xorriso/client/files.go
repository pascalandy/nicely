package client

import (
	"context"
	"io"
	"os"

	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
)

// piece is a part of a stored file that goes into a local file.
type piece struct {
	name string
	node Node
	part Range
}

// contentOf gives the bytes of a piece from the blocks of the image.
func (p piece) contentOf(f io.ReaderAt) (io.Reader, error) {
	r := p.node.reader(f)
	if _, err := io.CopyN(io.Discard, r, p.part.Offset); err != nil {
		return nil, err
	}
	return io.LimitReader(r, p.part.Count), nil
}

// save writes one local file from an image, and compares it with the blocks of the image.
// before and after are the parts of base that stay around the pieces.
func (c Client) save(ctx context.Context, call provider.Call, image string, session int64, target Target,
	plan func(im *Image) (args func(stage string) []string, pieces []piece, err error), base string, offset int64,
) (Written, error) {
	im, err := c.Read(ctx, call, image, session)
	if err != nil {
		return Written{}, err
	}
	if platform.CheckDistinctPaths(image, target.Output) != nil {
		return Written{}, refuse(SamePath, target.Output)
	}
	out, result, err := target.open()
	if err != nil {
		return Written{}, err
	}
	args, pieces, err := plan(im)
	if err != nil {
		return Written{}, err
	}
	for _, piece := range pieces {
		result.Estimate += piece.part.Count
	}
	if result.Estimate == 0 {
		return Written{}, refuse(EmptyOutput, image)
	}
	names := make([]string, len(pieces))
	for i, piece := range pieces {
		names[i] = piece.name
	}
	if err := c.sound(ctx, call, image, session, names...); err != nil {
		return Written{}, err
	}
	if target.DryRun {
		return result, nil
	}
	result.BytesWritten, err = publish(ctx, out, func(stage string) error {
		if base != "" {
			if err := copyFile(ctx, base, stage); err != nil {
				return err
			}
		}
		if _, err := c.exec(ctx, call, image, image, []string{"-osirrox", "on"}, load(session), input(image), args(stage)); err != nil {
			return err
		}
		// A stored file can have a mode that refuses its owner. The published copy gets its own mode.
		if err := os.Chmod(stage, 0o600); err != nil {
			return &RuntimeError{err}
		}
		return checkPieces(ctx, image, stage, pieces, base, offset)
	})
	return result, err
}

func checkPieces(ctx context.Context, image, stage string, pieces []piece, base string, offset int64) error {
	source, err := os.Open(image)
	if err != nil {
		return fileError(err, image, "")
	}
	defer func() { _ = source.Close() }()
	var parts []io.Reader
	var size int64
	for _, piece := range pieces {
		if piece.node.packed {
			return checkSize(stage, pieces, base)
		}
		content, err := piece.contentOf(source)
		if err != nil {
			return &RuntimeError{err}
		}
		parts = append(parts, content)
		size += piece.part.Count
	}
	if base != "" {
		old, err := os.Open(base)
		if err != nil {
			return fileError(err, base, "")
		}
		defer func() { _ = old.Close() }()
		const rest = 1 << 62
		parts = append([]io.Reader{io.NewSectionReader(old, 0, offset)}, parts...)
		parts = append(parts, io.NewSectionReader(old, offset+size, rest-offset-size))
	}
	want, _, err := hash(contextReader{ctx, io.MultiReader(parts...)})
	if err != nil {
		return err
	}
	got, err := os.Open(stage)
	if err != nil {
		return &RuntimeError{err}
	}
	defer func() { _ = got.Close() }()
	sum, _, err := hash(contextReader{ctx, got})
	if err == nil && sum != want {
		return broken("the output differs from the image")
	}
	return err
}

// checkSize is the only check for content that the image stores in the zisofs form.
func checkSize(stage string, pieces []piece, base string) error {
	info, err := os.Stat(stage)
	if err != nil {
		return &RuntimeError{err}
	}
	var size int64
	for _, piece := range pieces {
		size += piece.part.Count
	}
	if base == "" && info.Size() != size {
		return broken("the output has another size")
	}
	return nil
}

// ExtractFile writes one stored file.
func (c Client) ExtractFile(ctx context.Context, call provider.Call, image, wanted string, session int64, target Target) (Written, error) {
	return c.save(ctx, call, image, session, target, func(im *Image) (func(string) []string, []piece, error) {
		name, node, err := im.findFile(wanted)
		return func(stage string) []string { return []string{"-extract_single", name, stage} }, []piece{{name, node, Range{0, node.Size}}}, err
	}, "", 0)
}

// ExtractBytes writes a part of one stored file.
func (c Client) ExtractBytes(ctx context.Context, call provider.Call, image, wanted string, part Range, target Target) (Written, error) {
	return c.save(ctx, call, image, 0, target, func(im *Image) (func(string) []string, []piece, error) {
		name, node, err := im.findFile(wanted)
		if err == nil {
			err = part.check(node.Size)
		}
		return func(stage string) []string {
			return []string{"-extract_cut", name, number(part.Offset), number(part.Count), stage}
		}, []piece{{name, node, part}}, err
	}, "", 0)
}

// Join writes the content of several stored files, one after the other.
func (c Client) Join(ctx context.Context, call provider.Call, image string, wanted []string, target Target) (Written, error) {
	return c.save(ctx, call, image, 0, target, func(im *Image) (func(string) []string, []piece, error) {
		var names []string
		var pieces []piece
		for _, one := range wanted {
			name, node, err := im.findFile(one)
			if err != nil {
				return nil, nil, err
			}
			names, pieces = append(names, name), append(pieces, piece{name, node, Range{0, node.Size}})
		}
		return func(stage string) []string { return list("-concat", append([]string{"overwrite", stage}, names...)...) }, pieces, nil
	}, "", 0)
}

// Paste writes a copy of a local file in which the content of a stored file replaces the bytes at an offset.
func (c Client) Paste(ctx context.Context, call provider.Call, image, wanted, base string, offset int64, target Target) (Written, error) {
	if err := c.ready(ctx, call); err != nil {
		return Written{}, err
	}
	if err := guard(base); err != nil {
		return Written{}, err
	}
	if err := platform.CheckRegularInput(base); err != nil {
		return Written{}, fileError(err, base, BadInput)
	}
	info, err := os.Stat(base)
	if err != nil {
		return Written{}, fileError(err, base, "")
	}
	if offset < 0 || offset > info.Size() {
		return Written{}, refuse(BadRange, number(offset))
	}
	return c.save(ctx, call, image, 0, target, func(im *Image) (func(string) []string, []piece, error) {
		name, node, err := im.findFile(wanted)
		return func(stage string) []string {
			return []string{"-paste_in", name, stage, number(offset), number(node.Size)}
		}, []piece{{name, node, Range{0, node.Size}}}, err
	}, base, offset)
}
