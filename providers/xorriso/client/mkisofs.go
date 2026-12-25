package client

import (
	"context"
	"path"
	"path/filepath"
	"strings"

	"github.com/pascalandy/nicely/sdk/provider"
)

// MkisofsRequest describes a new image with the options of mkisofs.
type MkisofsRequest struct {
	Target
	Source, VolumeID string
	Joliet           bool
	// BootImage and EFIImage name files below Source.
	BootImage, EFIImage string
}

const catalogPath = "/boot.cat"

// bootTable is the end of the table that xorriso writes into a BIOS boot image. It cannot patch a shorter file.
const bootTable = 64

// Mkisofs writes a new image as mkisofs does. Its files belong to root and are readable by everyone.
func (c Client) Mkisofs(ctx context.Context, call provider.Call, req MkisofsRequest) (Written, error) {
	return c.compose(ctx, call, req.Target, req.Source, nil, req.VolumeID, req.Joliet,
		func(stage string, local map[string]localNode, _ []string) ([]string, string, error) {
			target, err := place(req.Source, "", local)
			if err != nil {
				return nil, "", err
			}
			// The options of mkisofs name files by their path in the image.
			stored := map[string]localNode{}
			for below, node := range local {
				stored[join(target, below)] = node
			}
			args := []string{"-as", "mkisofs", "--md5", "-r", "-o", stage}
			if req.VolumeID != "" {
				args = append(args, "-V", req.VolumeID)
			}
			if req.Joliet {
				args = append(args, "-J")
			}
			for _, name := range []string{req.BootImage, req.EFIImage} {
				if err := bootSource(name, stored); err != nil {
					return nil, "", err
				}
			}
			if req.BootImage != "" && stored["/"+inSource(req.BootImage)].size < bootTable {
				return nil, "", refuse(BootTooSmall, req.BootImage)
			}
			if req.BootImage != "" || req.EFIImage != "" {
				if _, taken := stored[catalogPath]; taken {
					return nil, "", refuse(EntryExists, catalogPath)
				}
				args = append(args, "-c", catalogPath[1:])
			}
			if req.BootImage != "" {
				args = append(args, "-b", inSource(req.BootImage), "-no-emul-boot", "-boot-load-size", "4", "-boot-info-table")
			}
			if req.EFIImage != "" {
				if req.BootImage != "" {
					args = append(args, "-eltorito-alt-boot")
				}
				args = append(args, "-e", inSource(req.EFIImage), "-no-emul-boot")
			}
			source := req.Source
			if !filepath.IsAbs(source) {
				source = "./" + source
			}
			return append(args, source, endOfList), target, nil
		}, func(now *Image) error {
			bios, efi := now.Platforms()
			if bios != count(req.BootImage) || efi != count(req.EFIImage) {
				return broken("the image lacks its boot images")
			}
			return nil
		})
}

func count(name string) int { return min(1, len(name)) }

func inSource(name string) string { return strings.TrimPrefix(path.Clean("/"+name), "/") }

func bootSource(name string, stored map[string]localNode) error {
	if name == "" {
		return nil
	}
	if _, err := entryPath(name); err != nil {
		return err
	}
	node, found := stored["/"+inSource(name)]
	switch {
	case !found:
		return refuse(FileNotFound, name)
	case node.kind != typeFile || node.size == 0:
		return refuse(EntryNotFile, name)
	}
	return nil
}
