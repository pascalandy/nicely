// Package client runs testdisk /list on one raw image file, and reads its text into a typed table.
package client

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

// Client holds the manifest that declares testdisk.
type Client struct{ Manifest []byte }

// Listing is the partition table of one image.
type Listing struct {
	Image      string
	Bytes      int64
	SectorSize int64
	Partitions []Partition
	// Fits is false when a partition ends after the image, such as in a cut copy of a disk.
	Fits bool
}

// LogRequest describes one log file.
type LogRequest struct {
	Image, Output string
	DryRun, Force bool
}

// LogResult is the listing with its published log, or the plan of a dry run.
type LogResult struct {
	Listing
	Output    string
	Written   int64
	Overwrite bool
	// TableType is a default of testdisk when TableDetected is false.
	TableType     string
	TableDetected bool
}

// minImage is one sector. testdisk exits 0 with an empty table for a shorter file.
const minImage = 512

// deviceRoot holds the devices of the machine, which the client never opens.
var deviceRoot = "/dev"

// formats are the marks of files that hold a disk image in another form. testdisk exits 0 with an empty table
// for a virtual disk or a compressed file, and exits 1 for EWF without its library.
// A fixed VHD is a raw image with a last sector of its own, so testdisk reads it well.
var formats = []struct {
	name, magic string
	offset      int
	compressed  bool
}{
	{name: "EWF (E01)", magic: "EVF\x09\x0d\x0a\xff\x00"},
	{name: "EWF (Ex01)", magic: "EVF2\x0d\x0a\x81\x00"},
	{name: "QCOW", magic: "QFI\xfb"},
	{name: "VMDK", magic: "KDMV"},
	{name: "VMDK", magic: "# Disk DescriptorFile"},
	{name: "VHDX", magic: "vhdxfile"},
	{name: "dynamic VHD", magic: "conectix"},
	{name: "VDI", magic: "\x7f\x10\xda\xbe", offset: 64},
	{name: "gzip", magic: "\x1f\x8b", compressed: true},
	{name: "xz", magic: "\xfd7zXZ\x00", compressed: true},
	{name: "zstd", magic: "\x28\xb5\x2f\xfd", compressed: true},
	{name: "bzip2", magic: "BZh", compressed: true},
	{name: "ZIP", magic: "PK\x03\x04", compressed: true},
	{name: "7z", magic: "7z\xbc\xaf\x27\x1c", compressed: true},
}

var tableType = regexp.MustCompile(`(?m)^Partition table type (\(auto\): |defaults to )(.+)$`)

func (c Client) program(image string, args ...string) wrap.Program {
	return wrap.Program{Name: "testdisk", Args: args, Env: map[string]string{"LC_ALL": "C"}, Manifest: c.Manifest, Input: image}
}

func (c Client) check(ctx context.Context, call provider.Call) error {
	if _, problem := wrap.Check(ctx, call, c.program("")); problem != nil {
		return &WrapError{*problem}
	}
	return nil
}

// imageArg keeps testdisk from reading a path as an option, such as /list or -list.
func imageArg(path string) string {
	if strings.HasPrefix(path, "/") && strings.Count(path, "/") == 1 {
		return "/" + path
	}
	return platform.FileArg(path)
}

func underDevices(path string) bool {
	full, err := filepath.Abs(path)
	return err == nil && strings.HasPrefix(full, deviceRoot+"/")
}

// checkImage finds a device before it opens anything, then returns the size of the image.
func checkImage(path string) (int64, error) {
	if underDevices(path) {
		return 0, &UsageError{"device", "the path is a device"}
	}
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		return 0, mapInput(path, err)
	}
	info, err := os.Stat(path)
	if err != nil {
		return 0, mapInput(path, err)
	}
	if info.Mode()&os.ModeDevice != 0 || underDevices(resolved) {
		return 0, &UsageError{"device", "the path is a device"}
	}
	if !info.Mode().IsRegular() {
		return 0, &UsageError{"image", "the path is no regular file"}
	}
	if err := platform.CheckRegularInput(path); err != nil {
		return 0, mapInput(path, err)
	}
	// A compressed image and a text VMDK can be shorter than one sector.
	if err := checkFormat(path); err != nil {
		return 0, err
	}
	if info.Size() < minImage {
		return 0, &PathError{CodeInvalidImage, path}
	}
	return info.Size(), nil
}

func checkFormat(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return mapInput(path, err)
	}
	defer func() { _ = f.Close() }()
	head, err := io.ReadAll(io.LimitReader(f, minImage))
	if err != nil {
		return &RuntimeError{err}
	}
	for _, format := range formats {
		if len(head) > format.offset && bytes.HasPrefix(head[format.offset:], []byte(format.magic)) {
			return &FormatError{path, format.name, format.compressed}
		}
	}
	return nil
}

// read runs testdisk with args, then /list -lu and the image, and reads its table.
func (c Client) read(ctx context.Context, call provider.Call, image string, size int64, args ...string) (Listing, error) {
	ended, problem := wrap.Exec(ctx, call, c.program(image, append(args, "/list", "-lu", imageArg(image))...))
	if problem != nil {
		return Listing{}, &WrapError{*problem}
	}
	if ended.Exit != 0 {
		return Listing{}, mapFailure(image, ended.Stdout)
	}
	t, err := parseTable(ended.Stdout)
	if err != nil {
		return Listing{}, &RuntimeError{err}
	}
	l := Listing{Image: image, Bytes: size, SectorSize: t.sectorSize, Partitions: t.partitions, Fits: true}
	for _, p := range t.partitions {
		if p.Last >= size/t.sectorSize {
			l.Fits = false
		}
	}
	return l, nil
}

// List reads the partition table of one image, and writes nothing.
func (c Client) List(ctx context.Context, call provider.Call, image string) (Listing, error) {
	if err := c.check(ctx, call); err != nil {
		return Listing{}, err
	}
	size, err := checkImage(image)
	if err != nil {
		return Listing{}, err
	}
	return c.read(ctx, call, image, size)
}

// Count leaves out the protective entry, which only announces a GPT.
func (l Listing) Count() int {
	n := 0
	for _, p := range l.Partitions {
		if p.Status != Protective {
			n++
		}
	}
	return n
}

// Log reads the same table, and publishes the log of testdisk. A dry run only checks both paths.
func (c Client) Log(ctx context.Context, call provider.Call, r LogRequest) (LogResult, error) {
	if err := c.check(ctx, call); err != nil {
		return LogResult{}, err
	}
	size, err := checkImage(r.Image)
	if err != nil {
		return LogResult{}, err
	}
	if err := platform.CheckDistinctPaths(r.Image, r.Output); err != nil {
		return LogResult{}, &UsageError{"output", err.Error()}
	}
	out := platform.FileOutput{Path: r.Output, Replace: r.Force}
	if err := out.Check(); err != nil {
		return LogResult{}, mapOutput(r.Output, err, false)
	}
	res := LogResult{Listing: Listing{Image: r.Image, Bytes: size}, Output: r.Output}
	if _, err := os.Lstat(r.Output); err == nil {
		res.Overwrite = true
	}
	if r.DryRun {
		return res, nil
	}
	// testdisk exits 0 when it cannot create the log. Publish then refuses the missing file.
	var failed error
	res.Written, err = out.Publish(func(stage string) error {
		res.Listing, failed = c.read(ctx, call, r.Image, size, "/logname", stage, "/log")
		return failed
	}, func(log io.Reader) error {
		text, err := io.ReadAll(log)
		if err != nil {
			return err
		}
		res.TableType, res.TableDetected, err = parseLog(text)
		return err
	})
	if failed != nil {
		return LogResult{}, failed
	}
	if err != nil {
		return LogResult{}, mapOutput(r.Output, err, true)
	}
	return res, nil
}

// parseLog finds the type of the table, and requires the analysis that follows it.
func parseLog(text []byte) (string, bool, error) {
	m := tableType.FindSubmatchIndex(text)
	if m == nil || !bytes.HasSuffix(text, []byte("\n")) || !bytes.Contains(text[m[1]:], []byte("\nAnalyse Disk ")) {
		return "", false, errors.New("the log is incomplete")
	}
	return string(text[m[4]:m[5]]), text[m[2]] == '(', nil
}
