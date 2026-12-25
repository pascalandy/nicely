package client

import (
	"context"
	"errors"
	"io"
	"os"
	"slices"

	"github.com/pascalandy/nicely/sdk/provider"
)

// copyFile gives a command a private copy that it may change in place.
func copyFile(ctx context.Context, from, to string) error {
	in, err := os.Open(from)
	if err != nil {
		return fileError(err, from, "")
	}
	defer func() { _ = in.Close() }()
	out, err := os.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return &RuntimeError{err}
	}
	if _, err := io.Copy(out, contextReader{ctx, in}); err != nil {
		_ = out.Close()
		return fileError(err, from, "")
	}
	return out.Close()
}

// inPlace changes a private copy of an image, checks it, and publishes it.
func (c Client) inPlace(ctx context.Context, call provider.Call, image string, target Target,
	plan func(old *Image) ([]string, error), check func(stage string, old *Image, result *Written) error, before ...string,
) (Written, error) {
	if err := c.ready(ctx, call); err != nil {
		return Written{}, err
	}
	if err := checkImage(image); err != nil {
		return Written{}, err
	}
	out, result, err := target.open()
	if err != nil {
		return Written{}, err
	}
	old, err := c.readImage(ctx, call, image, image, 0)
	if err != nil {
		return Written{}, err
	}
	args, err := plan(old)
	if err != nil {
		return Written{}, err
	}
	if target.DryRun {
		result.Estimate = old.Bytes
		return result, nil
	}
	result.BytesWritten, err = publish(ctx, out, func(stage string) error {
		if err := copyFile(ctx, image, stage); err != nil {
			return err
		}
		if _, err := c.exec(ctx, call, image, image, before, []string{address(stage)}, args); err != nil {
			return err
		}
		return check(stage, old, &result)
	})
	return result, err
}

// AppendSession adds a local file or folder in a new session. The blocks of the older sessions stay.
func (c Client) AppendSession(ctx context.Context, call provider.Call, image, source, wanted string, target Target) (Written, error) {
	if err := c.readySource(ctx, call, source, target); err != nil {
		return Written{}, err
	}
	var change edit
	return c.inPlace(ctx, call, image, target, func(old *Image) (args []string, err error) {
		if change, _, err = adding(ctx, old, source, wanted); err != nil {
			return nil, err
		}
		// Without these commands, the new session drops the Joliet tree and the boot images in silence.
		if old.Joliet {
			args = append(args, "-joliet", "on")
		}
		if len(old.Boot) > 0 {
			args = append(args, "-boot_image", "any", "keep")
		}
		return slices.Concat(args, change.args, []string{"-commit", "-end"}), c.sound(ctx, call, image, 0, "/")
	}, func(stage string, old *Image, result *Written) error {
		return c.inspect(ctx, call, image, stage, old, change, result)
	}, append(slices.Clone(allAttributes), "-dev")...)
}

// RevertSession makes an older session the newest one. The space of the later sessions becomes free.
func (c Client) RevertSession(ctx context.Context, call provider.Call, image string, session int64, target Target) (Written, error) {
	var want *Image
	return c.inPlace(ctx, call, image, target, func(old *Image) (args []string, err error) {
		index := slices.IndexFunc(old.Sessions, func(s Session) bool { return s.Number == session })
		if index < 0 {
			return nil, refuse(SessionNotFound, number(session))
		}
		if want, err = c.readImage(ctx, call, image, image, session); err != nil {
			return nil, err
		}
		return []string{"-truncate_overwritable", "session", number(session), "new", "-end"}, c.sound(ctx, call, image, session, "/")
	}, func(stage string, old *Image, result *Written) error {
		now, err := c.readResult(ctx, call, stage, image)
		if err != nil {
			return err
		}
		if err := compareImages(want, now, func(string) bool { return false }, &Written{}); err != nil {
			return err
		}
		if len(now.Sessions) != int(session) {
			return broken("another number of sessions")
		}
		result.Image = now
		return compareImages(old, now, func(string) bool { return true }, result)
	}, "-outdev")
}

// Blank makes a copy of an image that holds no file system any more.
func (c Client) Blank(ctx context.Context, call provider.Call, image string, target Target) (Written, error) {
	return c.inPlace(ctx, call, image, target, func(*Image) ([]string, error) {
		return []string{"-blank", "fast", "-end"}, nil
	}, func(stage string, old *Image, result *Written) error {
		var refused *SubjectError
		if err := checkImage(stage); !errors.As(err, &refused) || refused.Reason != InvalidImage {
			return broken("the image is not blank")
		}
		result.Removed, result.Image = old.count(), &Image{}
		return nil
	}, "-outdev")
}
