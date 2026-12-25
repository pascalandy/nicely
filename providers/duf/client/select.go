package client

import (
	"cmp"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// The device groups of duf, in the order of its tables.
var groups = []string{"local", "network", "fuse", "special", "loops", "binds"}

// apply returns the mounts that q selects, sorted. duf applies no selection to
// -json, so these are the rules of its tables, which intake.toml records. A
// filesystem that the caller asks about by its path is never hidden.
func (q Query) apply(mounts []Mount, places []place) []Mount {
	kept, all := inUse(mounts), q.All || len(places) > 0
	if len(places) > 0 {
		kept = holders(kept, places)
	}
	only, hide := pattern(q.OnlyMounts), pattern(q.HideMounts)
	kept = slices.DeleteFunc(kept, func(m Mount) bool {
		return !all && m.hidden() || !q.group(m) || !q.kind(m) ||
			len(q.OnlyMounts) > 0 && !only.MatchString(m.MountPoint) || hide.MatchString(m.MountPoint)
	})
	column := columns[cmp.Or(q.Sort, "mountpoint")]
	slices.SortStableFunc(kept, func(a, b Mount) int {
		return cmp.Or(cmp.Compare(slices.Index(groups, a.Group), slices.Index(groups, b.Group)), column(a, b))
	})
	return kept
}

// inUse keeps the last mount of each mount point. It hides the ones below, and
// duf reads its numbers for each of them.
func inUse(mounts []Mount) []Mount {
	last := map[string]int{}
	for i, m := range mounts {
		last[m.MountPoint] = i
	}
	kept := []Mount{}
	for i, m := range mounts {
		if last[m.MountPoint] == i {
			kept = append(kept, m)
		}
	}
	return kept
}

// place is a path of the caller, as given and without links. Both are absolute.
type place struct{ given, resolved string }

// holders returns the mounts that hold places, each once. A mounted device,
// such as /dev/sda1, stands for its mounts.
func holders(mounts []Mount, places []place) []Mount {
	held := make([]bool, len(mounts))
	for _, p := range places {
		at, device := -1, false
		for i, m := range mounts {
			if m.Device == p.given || m.Device == p.resolved {
				held[i], device = true, true
			}
			if inside(p.resolved, m.MountPoint) && (at < 0 || len(m.MountPoint) > len(mounts[at].MountPoint)) {
				at = i
			}
		}
		if at >= 0 && !device {
			held[at] = true
		}
	}
	kept := []Mount{}
	for i, m := range mounts {
		if held[i] {
			kept = append(kept, m)
		}
	}
	return kept
}

// inside compares whole folder names, so /data2 is not inside /data.
func inside(path, folder string) bool {
	rest, found := strings.CutPrefix(path, strings.TrimSuffix(folder, string(filepath.Separator)))
	return found && (rest == "" || rest[0] == filepath.Separator)
}

// hidden says that duf leaves out the mount without -all.
func (m Mount) hidden() bool {
	return m.Blocks == 0 || m.BlockSize == 0 || m.Device == "shm" || m.Device == "overlay" || m.Type == "autofs" ||
		m.Type == "squashfs" && strings.HasPrefix(m.MountPoint, "/snap")
}

// group applies --only and --hide. A loop device and a bind mount need their
// own group with --only.
func (q Query) group(m Mount) bool {
	names := []string{}
	if strings.HasPrefix(m.Device, "/dev/loop") {
		names = append(names, "loops")
	}
	if strings.Contains(m.Options, "bind") {
		names = append(names, "binds")
	}
	for _, name := range append(names, m.Group) {
		if slices.Contains(q.HideGroups, name) {
			return false
		}
	}
	if len(names) == 0 {
		names = []string{m.Group}
	}
	return len(q.OnlyGroups) == 0 || !slices.ContainsFunc(names, func(name string) bool { return !slices.Contains(q.OnlyGroups, name) })
}

// kind applies --only-fs and --hide-fs, which ignore case as duf does.
func (q Query) kind(m Mount) bool {
	named := func(types []string) bool {
		return slices.ContainsFunc(types, func(name string) bool { return strings.EqualFold(name, m.Type) })
	}
	return (len(q.OnlyTypes) == 0 || named(q.OnlyTypes)) && !named(q.HideTypes)
}

func by[T cmp.Ordered](key func(Mount) T) func(a, b Mount) int {
	return func(a, b Mount) int { return cmp.Compare(key(a), key(b)) }
}

// columns maps each --sort value of duf to its order.
var columns = map[string]func(a, b Mount) int{
	"mountpoint":   by(func(m Mount) string { return m.MountPoint }),
	"size":         by(func(m Mount) uint64 { return m.Total }),
	"used":         by(func(m Mount) uint64 { return m.Used }),
	"avail":        by(func(m Mount) uint64 { return m.Free }),
	"usage":        by(func(m Mount) float64 { return share(m.Used, m.Total) }),
	"inodes":       by(func(m Mount) uint64 { return m.Inodes }),
	"inodes_used":  by(func(m Mount) uint64 { return m.InodesUsed }),
	"inodes_avail": by(func(m Mount) uint64 { return m.InodesFree }),
	"inodes_usage": by(func(m Mount) float64 { return share(m.InodesUsed, m.Inodes) }),
	"type":         by(func(m Mount) string { return m.Type }),
	"filesystem":   by(func(m Mount) string { return m.Device }),
}

func share(used, total uint64) float64 {
	if total == 0 {
		return 0
	}
	return float64(used) / float64(total)
}

// pattern joins globs. A * matches any text, also a slash, and a ? matches one character.
func pattern(globs []string) *regexp.Regexp {
	quoted := make([]string, len(globs))
	for i, glob := range globs {
		quoted[i] = strings.NewReplacer(`\*`, ".*", `\?`, ".").Replace(regexp.QuoteMeta(glob))
	}
	return regexp.MustCompile(`(?s)^(?:` + strings.Join(quoted, "|") + `)$`)
}
