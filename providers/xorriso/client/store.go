package client

import (
	"context"
	"errors"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
)

// CreateRequest describes a new image.
type CreateRequest struct {
	Target
	// Place is the path in the image. Empty stores the content of a folder, or a file under its own name.
	Source, Place, VolumeID string
	Joliet                  bool
	Exclude                 []string
}

// place gives the path in the image for a source.
func place(source, wanted string, local map[string]localNode) (string, error) {
	if wanted != "" {
		return entryPath(wanted)
	}
	if local[""].kind == typeFolder {
		return "/", nil
	}
	return entryPath(filepath.Base(source))
}

// storing maps local files without their ACLs and attributes, then turns these on again for the write.
func storing(command ...string) []string { return slices.Concat(plainFiles, command, allAttributes) }

// Create writes a new image from a file or a folder.
func (c Client) Create(ctx context.Context, call provider.Call, req CreateRequest) (Written, error) {
	return c.compose(ctx, call, req.Target, req.Source, req.Exclude, req.VolumeID, req.Joliet,
		func(stage string, local map[string]localNode, exclude []string) ([]string, string, error) {
			for _, pattern := range req.Exclude {
				if _, err := path.Match(pattern, ""); err != nil || pattern == "" || strings.Contains(pattern, "/") {
					return nil, "", refuse(BadValue, pattern)
				}
			}
			target, err := place(req.Source, req.Place, local)
			if err != nil {
				return nil, "", err
			}
			if target == "/" && local[""].kind != typeFolder {
				return nil, "", refuse(EntryExists, target)
			}
			args := []string{"-md5", "on", "-outdev", address(stage)}
			if req.VolumeID != "" {
				args = append(args, "-volid", req.VolumeID)
			}
			if req.Joliet {
				args = append(args, "-joliet", "on")
			}
			for _, pattern := range exclude {
				args = append(args, "-not_leaf", pattern)
			}
			return append(args, "-map", platform.FileArg(req.Source), target), target, nil
		}, nil)
}

// compose writes an image that starts empty, and checks it against its source.
func (c Client) compose(ctx context.Context, call provider.Call, target Target, source string, exclude []string, volumeID string, joliet bool,
	plan func(stage string, local map[string]localNode, exclude []string) (args []string, place string, err error), check func(*Image) error,
) (Written, error) {
	if err := c.ready(ctx, call); err != nil {
		return Written{}, err
	}
	if err := guard(source); err != nil {
		return Written{}, err
	}
	if err := checkOutside(source, target.Output); err != nil {
		// An excluded output cannot enter the image. Its private folder must stay out too.
		var refused *SubjectError
		if !errors.As(err, &refused) || refused.Reason != OutputInside || !excluded(filepath.Base(target.Output), exclude) {
			return Written{}, err
		}
		exclude = append(slices.Clone(exclude), stagePrefix+"*")
	}
	out, result, err := target.open()
	if err != nil {
		return Written{}, err
	}
	run := func(stage string, end ...string) (text string, local map[string]localNode, root string, err error) {
		if local, err = readLocal(ctx, source, exclude); err != nil {
			return "", nil, "", err
		}
		args, root, err := plan(stage, local, exclude)
		if err != nil {
			return "", nil, "", err
		}
		subject := source
		if len(volumeID) > 32 {
			subject = volumeID
		}
		ended, err := c.start(ctx, call, source, "FAILURE", args, end)
		if err == nil && ended.Exit != 0 {
			err = failure(subject, ended.Stderr)
		}
		// After -as mkisofs, xorriso prints its results on stderr, because stdout could be the image.
		return string(ended.Stdout) + string(ended.Stderr), local, root, err
	}
	if target.DryRun {
		result.Estimate, err = estimate(ctx, func(stage string) (string, error) {
			text, _, _, err := run(stage, "-print_size", "-rollback_end")
			return text, err
		})
		return result, err
	}
	result.BytesWritten, err = publish(ctx, out, func(stage string) error {
		_, local, root, err := run(stage, "-commit", "-end")
		if err != nil {
			return err
		}
		now, err := c.readResult(ctx, call, stage, source)
		if err != nil {
			return err
		}
		if err := checkStored(local, root, now); err != nil {
			return err
		}
		for name := range now.Nodes {
			below := strings.TrimPrefix(strings.TrimPrefix(name, root), "/")
			if _, known := local[below]; !known && !inside(name)(root) && now.Nodes[name].Type != typeCatalog {
				return broken("an unknown entry: " + name)
			}
		}
		if volumeID != "" {
			if !sameLabel(volumeID, now.VolumeID) {
				return broken("another volume ID")
			}
			result.Verified++
		}
		if joliet && !now.Joliet {
			return broken("no Joliet tree")
		}
		result.Entries = now.count()
		result.Added, result.Image = result.Entries, now
		if check != nil {
			return check(now)
		}
		return nil
	})
	return result, err
}
