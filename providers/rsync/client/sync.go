package client

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"golang.org/x/sys/unix"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

// Transfer selects what a sync or a snapshot moves.
type Transfer struct {
	Exclude []string
	// Checksum compares the content of files with the same size and time.
	Checksum      bool
	Force, DryRun bool
}

func (t Transfer) flags() ([]string, error) {
	args, err := excludes(t.Exclude)
	if t.Checksum {
		args = append(args, "--checksum")
	}
	return args, err
}

// Synced counts the entries that a sync creates or changes in the destination.
type Synced struct {
	Created, Updated, Skipped int
	Bytes                     int64
	Changes                   []Change
}

// Sync copies the content of one folder into another and deletes nothing.
// Without force, it refuses before any change to an existing entry.
func (c Client) Sync(ctx context.Context, call provider.Call, source, destination string, t Transfer) (Synced, error) {
	if err := c.check(ctx, call); err != nil {
		return Synced{}, err
	}
	if err := checkFolders(source, destination); err != nil {
		return Synced{}, err
	}
	flags, err := t.flags()
	if err != nil {
		return Synced{}, err
	}
	// The time of a folder changes with each write in it, so a sync leaves it alone.
	flags = append(flags, "--omit-dir-times")
	plan, err := c.plan(ctx, call, source, destination, flags)
	if err != nil {
		return Synced{}, err
	}
	if plan.Updated > 0 && !t.Force {
		return Synced{}, coded(contract.ConfirmationRequired, destination)
	}
	if t.DryRun {
		return plan, nil
	}
	args := flags
	if !t.Force {
		// An entry that appears after the plan stays unchanged. The last check then reports it.
		args = append([]string{"--ignore-existing"}, flags...)
	}
	return plan, c.transfer(ctx, call, source, destination, args, flags)
}

// kept lists what a transfer keeps: links, permissions, and times, but no owner, group, or device.
// rsync ignores the umask with --perms, so --chmod removes what the umask of the caller denies.
func kept() []string {
	args := []string{"--recursive", "--links", "--perms", "--times"}
	mask := unix.Umask(0o077)
	unix.Umask(mask)
	var denied []string
	for class, name := range []string{"o", "g", "u"} {
		for bit, right := range []string{"x", "w", "r"} {
			if mask&(1<<(3*class+bit)) != 0 {
				denied = append(denied, name+"-"+right)
			}
		}
	}
	if len(denied) > 0 {
		args = append(args, "--chmod="+strings.Join(denied, ","))
	}
	return args
}

func tree(flags []string, source, destination string) []string {
	args := append(kept(), flags...)
	return append(args, "--itemize-changes", itemFormat, "--", folderArg(source), folderArg(destination))
}

// transfer runs rsync, then plans again with the flags of the check. A complete transfer leaves nothing to do.
func (c Client) transfer(ctx context.Context, call provider.Call, source, destination string, flags, check []string) error {
	ended, err := c.exec(ctx, call, source, tree(flags, source, destination)...)
	if err != nil {
		return err
	}
	if ended.Exit != 0 {
		return incomplete(destination, ended)
	}
	rest, err := c.plan(ctx, call, source, destination, check)
	if err != nil || rest.Created+rest.Updated > 0 {
		var outcome *OutcomeError
		if errors.As(err, &outcome) {
			return err
		}
		return coded(CodeSyncIncomplete, destination)
	}
	return nil
}

func (c Client) plan(ctx context.Context, call provider.Call, source, destination string, flags []string) (Synced, error) {
	args := append([]string{"--dry-run"}, tree(flags, source, destination)...)
	checksum := slices.Contains(flags, "--checksum")
	if checksum {
		args = append([]string{"--itemize-changes"}, args...)
	}
	ended, err := c.exec(ctx, call, source, args...)
	if err != nil {
		return Synced{}, err
	}
	if ended.Exit != 0 {
		err := mapFailure(source, ended)
		var known *Error
		if errors.As(err, &known) && known.Code == CodeDestinationConflict {
			known.Path = destination
		}
		return Synced{}, err
	}
	items, skipped, err := parseItems(ended.Stdout)
	if err != nil {
		return Synced{}, err
	}
	result := Synced{Skipped: skipped, Changes: []Change{}}
	for _, i := range items {
		if checksum {
			if err := readable(true, i, source); err != nil {
				return Synced{}, err
			}
			if i.unchanged() {
				continue
			}
		}
		if i.code[1] == 'f' && i.code[0] != '.' {
			result.Bytes += i.size
		}
		change := Change{Path: strings.ToValidUTF8(i.name, "\uFFFD"), Change: "created"}
		if i.created() {
			result.Created++
			// rsync silently deletes an entry of another type, such as a file where a folder goes.
			target := folderArg(destination) + strings.TrimSuffix(i.name, "/")
			if _, err := os.Lstat(target); err == nil && i.name != "./" {
				return Synced{}, coded(CodeDestinationConflict, target)
			}
		} else {
			change.Change = "updated"
			result.Updated++
		}
		result.Changes = append(result.Changes, change)
	}
	return result, nil
}

func checkSource(source string) (string, error) {
	info, err := os.Stat(source)
	if err != nil {
		return "", mapPath(source, "folder", err)
	}
	if !info.IsDir() {
		return "", usage("folder", "the source is not a folder")
	}
	real, err := absolute(source)
	if err != nil {
		return "", mapPath(source, "folder", err)
	}
	return real, nil
}

// parentOf keeps a link before ".." intact, which filepath.Dir would drop.
func parentOf(path string) (parent, name string) {
	parent, name = filepath.Split(strings.TrimRight(path, "/"))
	if parent == "" {
		parent = "./"
	}
	return parent, name
}

// newFolder gives the real path of a folder that does not exist yet, in a parent that accepts it.
func newFolder(path string) (string, error) {
	parent, name := parentOf(path)
	if name == "" || name == "." || name == ".." {
		return "", usage("folder", "the destination has no name")
	}
	real, err := absolute(parent)
	if err != nil {
		return "", mapPath(path, "folder", err)
	}
	return filepath.Join(real, name), writable(parent)
}

func writable(folder string) error {
	if err := unix.Access(folder, unix.W_OK|unix.X_OK); err != nil {
		return coded(CodePermissionDenied, folder)
	}
	return nil
}

func checkFolders(source, destination string) error {
	from, err := checkSource(source)
	if err != nil {
		return err
	}
	var to string
	info, err := os.Stat(destination)
	switch {
	case err == nil && !info.IsDir():
		return coded(CodeDestinationConflict, destination)
	case err == nil:
		if to, err = absolute(destination); err != nil {
			return mapPath(destination, "folder", err)
		}
		err = writable(destination)
	case errors.Is(err, fs.ErrNotExist):
		if _, err := os.Lstat(destination); err == nil {
			return coded(CodeDestinationConflict, destination)
		}
		to, err = newFolder(destination)
	default:
		return mapPath(destination, "folder", err)
	}
	if to != "" && (within(from, to) || within(to, from)) {
		return usage("overlap", "one folder holds the other")
	}
	return err
}

func within(parent, path string) bool {
	return path == parent || strings.HasPrefix(path, strings.TrimSuffix(parent, "/")+"/")
}
