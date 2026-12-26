package client

import (
	"context"
	"io"
	"io/fs"
	"os"
	"regexp"
	"slices"
	"strconv"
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
	if err := c.sound(ctx, call, image, session, root); err != nil {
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
	if err := c.sound(ctx, call, image, 0, "/"); err != nil {
		return Extracted{}, err
	}
	result := Extracted{Folder: folder, Creates: creates}
	into := folder
	if dryRun {
		// Only an extraction tells the names of the files.
		if into, err = os.MkdirTemp("", "ncly-xorriso-"); err != nil {
			return Extracted{}, &RuntimeError{err}
		}
		defer func() { _ = os.RemoveAll(into) }()
		creates = false
	}
	var report string
	result.Names, err = extractInto(ctx, into, creates, func(stage string) error {
		from, err := padded(ctx, image, stage+".iso")
		if err != nil {
			return err
		}
		ended, err := c.start(ctx, call, image, "FAILURE", []string{"-osirrox", "on", "-report_about", "NOTE"}, input(from), []string{"-extract_boot_images", stage})
		if err == nil && ended.Exit != 0 {
			err = failure(image, ended.Stderr)
		}
		report = string(ended.Stdout) + string(ended.Stderr)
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
			if err := sameBlocks(ctx, tree, stage+"/"+entry.Name(), image, report); err != nil {
				return nil, err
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
		_, err = checkFolder(folder, names)
		return names, err
	})
	return result, err
}

// padded gives an image with an empty block at its end: the image itself, or else a private copy.
// Without it, xorriso leaves out the last block of a boot file at the end of the image, and exits 0.
func padded(ctx context.Context, image, private string) (string, error) {
	blocks, err := claimedBlocks(image)
	if err != nil {
		return "", err
	}
	info, err := os.Stat(image)
	if err != nil {
		return "", fileError(err, image, "")
	}
	if info.Size() >= (blocks+1)*blockSize {
		return image, nil
	}
	if err := copyFile(ctx, image, private); err != nil {
		return "", err
	}
	if err := os.Truncate(private, (blocks+1)*blockSize); err != nil {
		return "", &RuntimeError{err}
	}
	return private, nil
}

// sameBlocks compares a boot file with its place in the image, as xorriso reports it.
func sameBlocks(ctx context.Context, tree *os.Root, name, image, report string) error {
	row := regexp.MustCompile(`(?m)/` + regexp.QuoteMeta(name) + ` : offset=(\d+) size=(\d+)$`).FindStringSubmatch(report)
	if row == nil {
		return broken("a boot file without its place")
	}
	offset, offsetErr := strconv.ParseInt(row[1], 10, 64)
	size, sizeErr := strconv.ParseInt(row[2], 10, 64)
	if offsetErr != nil || sizeErr != nil {
		return broken("unknown place of a boot file")
	}
	from, err := os.Open(image)
	if err != nil {
		return fileError(err, image, "")
	}
	defer func() { _ = from.Close() }()
	got, err := tree.Open(name)
	if err != nil {
		return &RuntimeError{err}
	}
	defer func() { _ = got.Close() }()
	want, _, err := hash(contextReader{ctx, io.NewSectionReader(from, offset, size)})
	if err != nil {
		return err
	}
	sum, _, err := hash(contextReader{ctx, got})
	if err == nil && sum != want {
		return broken("a boot file differs from the image")
	}
	return err
}
