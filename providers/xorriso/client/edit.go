package client

import (
	"context"
	"errors"
	"io"
	"os"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
)

// Target is the file that a command writes.
type Target struct {
	Output        string
	Force, DryRun bool
}

// Written reports a file that was written or planned.
type Written struct {
	Output       string
	Overwrite    bool
	BytesWritten int64
	// Estimate is the size that xorriso expects. Only a plan has it.
	Estimate int64
	// Entries counts the new image. The other counts compare it with the old one.
	Entries, Added, Removed, Changed int
	// Verified counts the requested settings that were read back from the new image.
	Verified int
	Image    *Image
}

func (t Target) open() (platform.FileOutput, Written, error) {
	out := platform.FileOutput{Path: t.Output, Replace: t.Force}
	if err := guard(t.Output); err != nil {
		var refused *SubjectError
		if errors.As(err, &refused) && refused.Reason == BadInput {
			return out, Written{}, refuse(BadOutput, t.Output)
		}
		return out, Written{}, err
	}
	if err := out.Check(); err != nil {
		return out, Written{}, outputError(err, t.Output, BadOutput)
	}
	_, err := os.Lstat(t.Output)
	return out, Written{Output: t.Output, Overwrite: err == nil}, nil
}

// publish checks the file in its private place, then publishes the same bytes.
func publish(ctx context.Context, out platform.FileOutput, produce func(stage string) error) (int64, error) {
	var want [32]byte
	size, err := out.Publish(func(stage string) error {
		if err := produce(stage); err != nil {
			return err
		}
		f, err := os.Open(stage)
		if err != nil {
			return &RuntimeError{err}
		}
		defer func() { _ = f.Close() }()
		want, _, err = hash(contextReader{ctx, f})
		return err
	}, func(r io.Reader) error {
		sum, _, err := hash(contextReader{ctx, r})
		if err == nil && sum != want {
			return broken("the result changed after its check")
		}
		return err
	})
	return size, publishError(ctx, err, out.Path)
}

// edit is one change of an image.
type edit struct {
	args []string
	// boot replaces the commands that keep the boot data.
	boot []string
	// newLayout allows a change of the partition table and of the boot images.
	newLayout bool
	// touched names the entries that may change.
	touched func(name string) bool
	// check reads the result, and counts the requested settings that it finds.
	check func(stage string, now *Image) (int, error)
}

// replay repeats the boot images, the partition table, and the appended partitions of the old image.
// Without it, xorriso drops an appended partition in silence.
var replay = []string{"-boot_image", "any", "replay"}

// rewrite writes a changed copy of an image, checks every entry of it, and publishes it.
func (c Client) rewrite(ctx context.Context, call provider.Call, image string, target Target, plan func(old *Image) (edit, error)) (Written, error) {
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
	run := func(stage string, end ...string) (string, *Image, edit, error) {
		old, err := c.readImage(ctx, call, image, image, 0)
		if err != nil {
			return "", nil, edit{}, err
		}
		change, err := plan(old)
		if err != nil {
			return "", nil, edit{}, err
		}
		// The copy gets new checksums, which would hide the damage.
		if err := c.sound(ctx, call, image, 0, "/"); err != nil {
			return "", nil, edit{}, err
		}
		// The image stays unwritten, because the output is another file. A read-only access would also block the output.
		before := append(slices.Clone(allAttributes), "-indev", address(image), "-outdev", address(stage))
		if old.Joliet {
			before = append(before, "-joliet", "on")
		}
		if change.boot == nil && (len(old.SystemArea) > 0 || len(old.Boot) > 0) {
			change.boot = replay
		}
		text, err := c.exec(ctx, call, image, image, before, change.boot, change.args, []string{"-changes_pending", "yes"}, end)
		if err != nil && len(old.SystemArea) > 0 && change.boot != nil {
			err = lostLayout(err, image)
		}
		return text, old, change, err
	}
	if target.DryRun {
		result.Estimate, err = estimate(ctx, func(stage string) (string, error) {
			text, _, _, err := run(stage, "-print_size", "-rollback_end")
			return text, err
		})
		return result, err
	}
	result.BytesWritten, err = publish(ctx, out, func(stage string) error {
		_, old, change, err := run(stage, "-commit", "-end")
		if err != nil {
			return err
		}
		return c.inspect(ctx, call, image, stage, old, change, &result)
	})
	return result, err
}

// lostLayout names the cause when xorriso cannot repeat the partition table of an image.
func lostLayout(err error, image string) error {
	var failed *RuntimeError
	if errors.As(err, &failed) {
		return refuse(BootLayoutLost, image)
	}
	return err
}

// inspect compares a new image with the old one. Each entry outside the change must stay the same.
func (c Client) inspect(ctx context.Context, call provider.Call, image, stage string, old *Image, change edit, result *Written) error {
	now, err := c.readResult(ctx, call, stage, image)
	if err != nil {
		return err
	}
	if !change.newLayout && (!slices.Equal(old.layout(), now.layout()) || !sameBoot(old.Boot, now.Boot)) {
		return refuse(BootLayoutLost, image)
	}
	if old.Joliet && !now.Joliet {
		return broken("the Joliet tree is lost")
	}
	if err := compareImages(old, now, change.touched, result); err != nil {
		return err
	}
	result.Image = now
	if change.check != nil {
		result.Verified, err = change.check(stage, now)
	}
	return err
}

// readResult reads an image that xorriso wrote. A damaged one is a failure of xorriso, and not of the input.
func (c Client) readResult(ctx context.Context, call provider.Call, stage, subject string) (*Image, error) {
	now, err := c.readImage(ctx, call, stage, subject, 0)
	var refused *SubjectError
	if errors.As(err, &refused) {
		return nil, broken(refused.Error())
	}
	return now, err
}

func sameBoot(old, now []BootImage) bool {
	return slices.EqualFunc(old, now, func(a, b BootImage) bool { return a.Platform == b.Platform && a.Path == b.Path })
}

func compareImages(old, now *Image, touched func(string) bool, result *Written) error {
	result.Entries = now.count()
	for name, before := range old.Nodes {
		after, kept := now.Nodes[name]
		if before.Type == typeCatalog || after.Type == typeCatalog {
			continue
		}
		same := kept && sameEntry(before, after, old.bootFile(name) || now.bootFile(name))
		switch {
		case same:
			continue
		case !touched(name):
			return broken("another entry changed: " + name)
		case kept:
			result.Changed++
		default:
			result.Removed++
		}
	}
	for name, node := range now.Nodes {
		if _, known := old.Nodes[name]; known || node.Type == typeCatalog {
			continue
		}
		if !touched(name) {
			return broken("another entry appeared: " + name)
		}
		result.Added++
	}
	return nil
}

func (im *Image) count() int {
	total := 0
	for _, node := range im.Nodes {
		if node.Type != typeCatalog {
			total++
		}
	}
	return total
}

// sameEntry ignores the time of a folder, because a change below it sets a new one.
func sameEntry(a, b Node, patched bool) bool {
	content := patched || a.packed || b.packed || a.sum == b.sum
	return a.Type == b.Type && a.Mode == b.Mode && a.Owner == b.Owner && a.Group == b.Group &&
		a.Size == b.Size && a.Target == b.Target && content && (a.Type == typeFolder || a.Modified.Equal(b.Modified))
}

// estimate gives a run an output that it never writes, and reads the size that it prints.
func estimate(ctx context.Context, run func(stage string) (string, error)) (int64, error) {
	folder, err := os.MkdirTemp("", "ncly-xorriso-")
	if err != nil {
		return 0, &RuntimeError{err}
	}
	defer func() { _ = os.RemoveAll(folder) }()
	text, err := run(folder + "/plan.iso")
	if err != nil {
		return 0, err
	}
	if stop := stopped(ctx); stop != nil {
		return 0, stop
	}
	blocks, err := strconv.ParseInt(strings.TrimSuffix(field(lines(text), "Image size"), "s"), 10, 64)
	if err != nil {
		return 0, broken("no size of the planned image")
	}
	return blocks * blockSize, nil
}

// inside names an entry and what it holds.
func inside(root string) func(string) bool {
	return func(name string) bool {
		return root == "/" || name == root || strings.HasPrefix(name, root+"/")
	}
}

// around also names the folders above an entry, because xorriso creates the missing ones.
func around(root string) func(string) bool {
	return func(name string) bool { return inside(root)(name) || inside(name)(root) }
}

// vacant refuses a place in the image that is taken, or that lies below a file.
func (im *Image) vacant(name string) error {
	if _, taken := im.Nodes[name]; taken {
		return refuse(EntryExists, name)
	}
	for folder := path.Dir(name); folder != "/"; folder = path.Dir(folder) {
		if node, found := im.Nodes[folder]; found && node.Type != typeFolder {
			return refuse(EntryNotFolder, folder)
		}
	}
	return nil
}

func (im *Image) find(name string) (string, Node, error) {
	place, err := entryPath(name)
	if err != nil {
		return "", Node{}, err
	}
	node, found := im.Nodes[place]
	if !found {
		return "", Node{}, refuse(EntryNotFound, name)
	}
	return place, node, nil
}

// findFile returns a stored file whose content the caller needs.
func (im *Image) findFile(name string) (string, Node, error) {
	place, node, err := im.find(name)
	if err == nil && node.Type != typeFile {
		err = refuse(EntryNotFile, name)
	}
	return place, node, err
}
