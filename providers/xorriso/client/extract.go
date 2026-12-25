package client

import (
	"context"
	"io/fs"
	"os"
	"slices"
	"strings"

	"github.com/pascalandy/nicely/sdk/provider"
)

// Extracted reports what an extraction wrote or plans to write.
type Extracted struct {
	Folder string
	// Creates is true when the folder did not exist.
	Creates bool
	Entries int
	Bytes   int64
	Names   []string
}

// stagePrefix starts the name of each private folder, as platform.FileOutput names its own.
const stagePrefix = ".ncly-"

// layoutOf returns what an image must leave in the folder, by the path below it.
func layoutOf(im *Image, root string) (map[string]Node, []string, error) {
	final, top := map[string]Node{}, []string{}
	for name, node := range im.Nodes {
		below := strings.TrimPrefix(strings.TrimPrefix(name, root), "/")
		if !inside(root)(name) || below == "" {
			continue
		}
		parts := strings.Split(below, "/")
		if slices.Contains(parts, "..") || slices.Contains(parts, ".") || slices.Contains(parts, "") {
			return nil, nil, refuse(UnsafeEntry, name)
		}
		switch node.Type {
		case typeFile, typeFolder, typeCatalog:
		case typeLink:
			if !staysInside(below, node.Target) {
				return nil, nil, refuse(UnsafeEntry, name)
			}
		default:
			return nil, nil, refuse(UnsafeEntry, name)
		}
		final[below] = node
		if len(parts) == 1 {
			top = append(top, below)
		}
	}
	slices.Sort(top)
	return final, top, nil
}

// staysInside lets a link start with "..", but not after another element, because that element can be a link.
func staysInside(name, target string) bool {
	if target == "" || target[0] == '/' {
		return false
	}
	depth, down := strings.Count(name, "/"), false
	for part := range strings.SplitSeq(target, "/") {
		switch part {
		case "", ".":
		case "..":
			if depth--; down || depth < 0 {
				return false
			}
		default:
			down = true
		}
	}
	return true
}

// Extract writes what a folder of the image holds below a local folder. It never replaces an entry there.
func (c Client) Extract(ctx context.Context, call provider.Call, image, wanted, folder string, session int64, dryRun bool) (Extracted, error) {
	im, err := c.Read(ctx, call, image, session)
	if err != nil {
		return Extracted{}, err
	}
	root, node, err := im.find(wanted)
	if err != nil {
		return Extracted{}, err
	}
	if node.Type != typeFolder {
		return Extracted{}, refuse(EntryNotFolder, wanted)
	}
	final, top, err := layoutOf(im, root)
	if err != nil {
		return Extracted{}, err
	}
	creates, err := checkFolder(folder, top)
	if err != nil {
		return Extracted{}, err
	}
	result := Extracted{Folder: folder, Creates: creates, Entries: len(final), Names: top}
	for _, node := range final {
		result.Bytes += node.Size
	}
	if dryRun {
		return result, nil
	}
	_, err = extractInto(ctx, folder, creates, func(stage string) error {
		_, err := c.exec(ctx, call, image, root, []string{"-osirrox", "on"}, load(session), input(image), []string{"-extract", root, stage})
		return err
	}, func(tree *os.Root, stage string, allowed fs.FileMode) ([]string, error) {
		return top, checkTree(ctx, tree, stage, final, allowed)
	})
	return result, err
}

// ExtractBoot writes the boot images, the catalog, and the boot code of an image below a local folder.
func (c Client) ExtractBoot(ctx context.Context, call provider.Call, image, folder string, dryRun bool) (Extracted, error) {
	im, err := c.Read(ctx, call, image, 0)
	if err != nil {
		return Extracted{}, err
	}
	if len(im.Boot) == 0 && len(im.SystemArea) == 0 {
		return Extracted{}, refuse(NoBootData, image)
	}
	creates, err := checkFolder(folder, nil)
	if err != nil {
		return Extracted{}, err
	}
	result := Extracted{Folder: folder, Creates: creates}
	if dryRun {
		return result, nil
	}
	result.Names, err = extractInto(ctx, folder, creates, func(stage string) error {
		_, err := c.exec(ctx, call, image, image, []string{"-osirrox", "on"}, input(image), []string{"-extract_boot_images", stage})
		return err
	}, func(tree *os.Root, stage string, allowed fs.FileMode) ([]string, error) {
		entries, err := fs.ReadDir(tree.FS(), stage)
		if err != nil {
			return nil, &RuntimeError{err}
		}
		names, images := []string{}, 0
		for _, entry := range entries {
			info, err := entry.Info()
			if err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
				return nil, broken("an empty boot file")
			}
			if err := tree.Chmod(stage+"/"+entry.Name(), info.Mode().Perm()&allowed); err != nil {
				return nil, &RuntimeError{err}
			}
			if strings.HasPrefix(entry.Name(), "eltorito_img") {
				images++
			}
			result.Bytes += info.Size()
			names = append(names, entry.Name())
		}
		if images != len(im.Boot) || len(names) == 0 {
			return nil, broken("a boot image is missing")
		}
		result.Entries = len(names)
		return names, nil
	})
	return result, err
}
