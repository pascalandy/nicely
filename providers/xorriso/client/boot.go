package client

import (
	"context"
	"io"
	"os"
	"regexp"
	"strconv"
	"strings"

	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
)

// SetBoot makes a stored file the only El Torito boot image.
func (c Client) SetBoot(ctx context.Context, call provider.Call, image, wanted string, efi bool, target Target) (Written, error) {
	return c.rewrite(ctx, call, image, target, func(old *Image) (edit, error) {
		name, node, err := old.findFile(wanted)
		if err != nil {
			return edit{}, err
		}
		if node.Size == 0 {
			return edit{}, refuse(EntryNotFile, wanted)
		}
		if !efi && node.Size < bootTable {
			return edit{}, refuse(BootTooSmall, wanted)
		}
		if old.Partitions() > 0 {
			return edit{}, refuse(BootLayoutLost, image)
		}
		catalog := catalogPath
		for entry, node := range old.Nodes {
			if node.Type == typeCatalog {
				catalog = entry
			}
		}
		if entry, taken := old.Nodes[catalog]; taken && entry.Type != typeCatalog {
			return edit{}, refuse(EntryExists, catalog)
		}
		settings := []string{"bin_path=" + name, "cat_path=" + catalog, "emul_type=none"}
		platformName := "BIOS"
		if efi {
			platformName = "UEFI"
			settings = append(settings, "platform_id=0xef", "load_size=full")
		} else {
			settings = append(settings, "load_size=2048", "boot_info_table=on")
		}
		args := []string{}
		for _, setting := range settings {
			args = append(args, "-boot_image", "any", setting)
		}
		return edit{
			boot: []string{"-boot_image", "any", "discard"}, args: args, newLayout: true,
			touched: func(entry string) bool { return entry == name || old.bootFile(entry) },
			check: func(_ string, now *Image) (int, error) {
				if len(now.Boot) != 1 || now.Boot[0].Path != name || now.Boot[0].Platform != platformName {
					return 0, broken("another boot image")
				}
				return 1, nil
			},
		}, nil
	})
}

// RemoveBoot removes the El Torito boot images and their catalog. The files stay.
func (c Client) RemoveBoot(ctx context.Context, call provider.Call, image string, target Target) (Written, error) {
	return c.rewrite(ctx, call, image, target, func(old *Image) (edit, error) {
		if len(old.Boot) == 0 {
			return edit{}, refuse(NoBootData, image)
		}
		if old.Partitions() > 0 {
			return edit{}, refuse(BootLayoutLost, image)
		}
		return edit{
			boot: []string{"-boot_image", "any", "discard"}, newLayout: true, touched: old.bootFile,
			check: func(_ string, now *Image) (int, error) {
				if len(now.Boot) != 0 {
					return 0, broken("a boot image stays")
				}
				return 1, nil
			},
		}, nil
	})
}

var partitionType = regexp.MustCompile(`^0x[0-9a-fA-F]{2}$`)

// AppendPartition adds a file system image as a partition after the ISO file system.
func (c Client) AppendPartition(ctx context.Context, call provider.Call, image, source, index, kind string, target Target) (Written, error) {
	position, err := strconv.Atoi(index)
	if err != nil || position < 1 || position > 4 {
		return Written{}, refuse(BadValue, index)
	}
	if !partitionType.MatchString(kind) {
		return Written{}, refuse(BadValue, kind)
	}
	if err := c.readySource(ctx, call, source, target); err != nil {
		return Written{}, err
	}
	if err := platform.CheckRegularInput(source); err != nil {
		return Written{}, fileError(err, source, BadInput)
	}
	return c.rewrite(ctx, call, image, target, func(old *Image) (edit, error) {
		local, err := readLocal(ctx, source, nil)
		if err != nil {
			return edit{}, err
		}
		if local[""].size == 0 {
			return edit{}, refuse(BadInput, source)
		}
		if _, taken := old.partition(position); taken {
			return edit{}, refuse(EntryExists, index)
		}
		before := old.Partitions()
		return edit{
			args:      []string{"-append_partition", index, kind, platform.FileArg(source)},
			newLayout: true, touched: func(string) bool { return false },
			check: func(stage string, now *Image) (int, error) {
				if now.Partitions() <= before || !sameBoot(old.Boot, now.Boot) {
					return 0, refuse(BootLayoutLost, image)
				}
				start, found := now.partition(position)
				if !found {
					return 0, broken("the partition is missing")
				}
				return 1, samePart(ctx, stage, start*512, local[""])
			},
		}, nil
	})
}

// partition returns the first sector of a row of the MBR partition table.
func (im *Image) partition(position int) (int64, bool) {
	for _, line := range im.SystemArea {
		label, value, _ := strings.Cut(line, ":")
		words := strings.Fields(value)
		if strings.TrimSpace(label) == "MBR partition" && len(words) == 5 && words[0] == strconv.Itoa(position) {
			start, err := strconv.ParseInt(words[3], 10, 64)
			return start, err == nil
		}
	}
	return 0, false
}

// samePart compares the bytes of a partition with the file that it came from.
func samePart(ctx context.Context, stage string, start int64, want localNode) error {
	f, err := os.Open(stage)
	if err != nil {
		return &RuntimeError{err}
	}
	defer func() { _ = f.Close() }()
	sum, _, err := hash(contextReader{ctx, io.NewSectionReader(f, start, want.size)})
	if err == nil && sum != want.sum {
		return broken("the partition differs from its file")
	}
	return err
}
