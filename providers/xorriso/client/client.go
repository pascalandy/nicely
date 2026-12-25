package client

import (
	"context"
	"encoding/binary"
	"errors"
	"io"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

const (
	blockSize = 2048
	// listingLimit bounds the text of a listing or a comparison.
	listingLimit = 200_000_000
	// endOfList ends a list of paths. Each path that this client passes in a list starts with a slash.
	endOfList = ":end-of-list:"
)

// Client runs GNU xorriso.
type Client struct{ Manifest []byte }

// environment fixes the language and the time zone of the output. An empty value removes the variable.
func environment() map[string]string {
	return map[string]string{"LC_ALL": "C", "TZ": "UTC", "SOURCE_DATE_EPOCH": "", "MKISOFSRC": ""}
}

// settings start each run: no startup file, no pattern, one exit for each failure, and names in C notation.
var settings = []string{
	"-no_rc", "-report_about", "WARNING", "-return_with", "SORRY", "32",
	"-charset", "UTF-8", "-local_charset", "UTF-8", "-iso_rr_pattern", "off", "-disk_pattern", "off",
	"-backslash_codes", "encode_output", "-list_delimiter", endOfList,
}

// allAttributes loads and stores ACLs, extended attributes, chattr flags, project IDs, and checksums.
// Without it, a changed copy loses them.
var allAttributes = []string{"-acl", "on", "-xattr", "any", "-lfa_flags", "on", "-projid", "on", "-md5", "on"}

// plainFiles keeps the ACLs and attributes of local files out of the image.
var plainFiles = []string{"-acl", "off", "-xattr", "off", "-lfa_flags", "off", "-projid", "off"}

func (c Client) program(input string, args []string) wrap.Program {
	return wrap.Program{
		Name: "xorriso", Args: args, Env: environment(), OutputLimit: listingLimit, Manifest: c.Manifest, Input: input,
	}
}

func (c Client) ready(ctx context.Context, call provider.Call) error {
	if _, problem := wrap.Check(ctx, call, c.program("", nil)); problem != nil {
		return &WrapOutcomeError{*problem}
	}
	return nil
}

func (c Client) start(ctx context.Context, call provider.Call, input, abortOn string, args ...[]string) (wrap.Ended, error) {
	all := append(slices.Clone(settings), "-abort_on", abortOn)
	ended, problem := wrap.Exec(ctx, call, c.program(input, append(all, slices.Concat(args...)...)))
	if problem != nil {
		return wrap.Ended{}, &WrapOutcomeError{*problem}
	}
	return ended, nil
}

// exec runs xorriso and maps each failure. subject names what the failure is about.
func (c Client) exec(ctx context.Context, call provider.Call, input, subject string, args ...[]string) (string, error) {
	ended, err := c.start(ctx, call, input, "FAILURE", args...)
	if err != nil {
		return "", err
	}
	if ended.Exit != 0 {
		return "", failure(subject, ended.Stderr)
	}
	return string(ended.Stdout), nil
}

// address makes xorriso treat a path as a file, and never as a drive.
func address(path string) string { return "stdio:" + platform.FileArg(path) }

// input opens an image that a run only reads.
func input(path string) []string {
	return []string{"-drive_access", "shared:readonly", "-indev", address(path)}
}

// list ends the paths of a command that takes several.
func list(command string, words ...string) []string {
	return append(append([]string{command}, words...), endOfList)
}

// guard refuses each path that is, or resolves to, an address below /dev.
func guard(paths ...string) error {
	for _, name := range paths {
		if name == "" || strings.ContainsRune(name, 0) {
			return refuse(BadInput, name)
		}
		if strings.HasPrefix(name, "stdio:/dev") || inDevices(name) || inDevices(resolve(name)) {
			return refuse(DeviceRefused, name)
		}
		if info, err := os.Stat(name); err == nil && info.Mode()&os.ModeDevice != 0 {
			return refuse(DeviceRefused, name)
		}
	}
	return nil
}

func inDevices(name string) bool {
	full, err := filepath.Abs(name)
	return err != nil || full == "/dev" || strings.HasPrefix(full, "/dev/")
}

// resolve follows the links of the longest part of a path that exists.
func resolve(name string) string {
	if real, err := filepath.EvalSymlinks(name); err == nil {
		return real
	}
	folder, base := filepath.Split(strings.TrimRight(name, "/"))
	if folder == "" {
		folder = "."
	}
	if link, err := os.Readlink(name); err == nil {
		if filepath.IsAbs(link) {
			return link
		}
		return folder + "/" + link
	}
	if folder == name || folder == "/" {
		return name
	}
	if real, err := filepath.EvalSymlinks(folder); err == nil {
		return real + "/" + base
	}
	return resolve(strings.TrimRight(folder, "/")) + "/" + base
}

// entryPath gives the absolute form of a path inside an image.
func entryPath(name string) (string, error) {
	if name == "" || strings.ContainsRune(name, 0) || slices.Contains(strings.Split(name, "/"), "..") {
		return "", refuse(BadEntry, name)
	}
	return path.Clean("/" + name), nil
}

// claimedBlocks reads the size that an image claims in its primary volume descriptor and in its partition table.
// xorriso takes a missing file or any other file for an empty image, and exits 0.
func claimedBlocks(name string) (int64, error) {
	if err := guard(name); err != nil {
		return 0, err
	}
	if err := platform.CheckRegularInput(name); err != nil {
		return 0, fileError(err, name, BadInput)
	}
	f, err := os.Open(name)
	if err != nil {
		return 0, fileError(err, name, "")
	}
	defer func() { _ = f.Close() }()
	block := make([]byte, blockSize)
	if _, err := f.ReadAt(block, 16*blockSize); errors.Is(err, io.EOF) {
		return 0, refuse(InvalidImage, name)
	} else if err != nil {
		return 0, fileError(err, name, "")
	}
	// The descriptor stores its size in both byte orders. Some programs leave the second one empty.
	blocks, second := binary.LittleEndian.Uint32(block[80:]), binary.BigEndian.Uint32(block[84:])
	if string(block[:7]) != "\x01CD001\x01" || blocks < 17 || second != 0 && second != blocks {
		return 0, refuse(InvalidImage, name)
	}
	sectors, err := partitionEnd(f)
	if err != nil {
		return 0, fileError(err, name, "")
	}
	return max(int64(blocks), (sectors+3)/4), nil
}

// checkImage refuses a file that is not a complete ISO 9660 image.
func checkImage(name string) error {
	blocks, err := claimedBlocks(name)
	if err != nil {
		return err
	}
	info, err := os.Stat(name)
	if err != nil {
		return fileError(err, name, "")
	}
	if info.Size() < blocks*blockSize {
		return refuse(InvalidImage, name)
	}
	return nil
}
