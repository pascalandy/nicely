package client

import (
	"bufio"
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// localBackends names the backends of sane-backends 1.4.0 that reach a scanner of this machine.
// It leaves out net, escl, and dell1600n_net, which only reach a scanner through the network.
var localBackends = strings.Fields(`
abaton agfafocus apple artec artec_eplus48u as6e avision bh canon canon630u canon_dr canon_lide70 canon_pp
cardscan coolscan coolscan2 coolscan3 dc210 dc240 dc25 dmc epjitsu epson epson2 epsonds fujitsu genesys gphoto2
gt68xx hp hp3500 hp3900 hp4200 hp5400 hp5590 hpljm1005 hpsj5s hs2p ibm kodak kodakaio kvs1025 kvs20xx kvs40xx
leo lexmark lexmark_x2600 ma1509 magicolor matsushita microtek microtek2 mustek mustek_pp mustek_usb mustek_usb2
nec niash p5 pie pieusb pint pixma plustek plustek_pp pnm qcam ricoh ricoh2 rts8891 s9036 sceptre sharp sm3600
sm3840 snapscan sp15c st400 stv680 tamarack teco1 teco2 teco3 test u12 umax umax1220u umax_pp v4l xerox_mfp`)

// networkConfigs names the files that can hold lines about scanners of the network.
var networkConfigs = []string{"epson2.conf", "epsonds.conf", "kodakaio.conf", "magicolor.conf", "pixma.conf", "xerox_mfp.conf"}

var defaultConfigDirs = []string{
	"/etc/sane.d", "/opt/homebrew/etc/sane.d", "/usr/local/etc/sane.d", "/home/linuxbrew/.linuxbrew/etc/sane.d",
}

// configDirs follows SANE_CONFIG_DIR as SANE does, but never adds the current folder.
func configDirs() []string {
	set := os.Getenv("SANE_CONFIG_DIR")
	if set == "" {
		return defaultConfigDirs
	}
	dirs := slices.DeleteFunc(strings.Split(set, ":"), func(dir string) bool { return dir == "" })
	if strings.HasSuffix(set, ":") {
		dirs = append(dirs, defaultConfigDirs...)
	}
	return dirs
}

// localConfig fills dir with the settings of SANE, without the backends and lines
// that use the network. It returns the backends that it leaves out of the list of scanners.
// Backends replace those of dll.conf when the caller names some.
func localConfig(dir string, backends []string) ([]string, error) {
	var enabled []string
	for _, source := range configDirs() {
		source, err := filepath.Abs(source)
		if err != nil {
			return nil, err
		}
		entries, err := os.ReadDir(source)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		for _, entry := range entries {
			name, from := entry.Name(), filepath.Join(source, entry.Name())
			if _, err := os.Lstat(filepath.Join(dir, name)); err == nil {
				continue // An earlier folder has this file.
			}
			switch {
			case name == "dll.d":
				names, err := extraBackends(from)
				if err != nil {
					return nil, err
				}
				enabled = append(enabled, names...)
			case name == "dll.conf" || name == "dll.aliases" || slices.Contains(networkConfigs, name):
				lines, err := configLines(from)
				if err != nil {
					return nil, err
				}
				if name == "dll.conf" {
					enabled = append(enabled, lines...)
				}
				lines = slices.DeleteFunc(lines, usesNetwork)
				if err := writeLines(filepath.Join(dir, name), lines); err != nil {
					return nil, err
				}
			default:
				if err := os.Symlink(from, filepath.Join(dir, name)); err != nil {
					return nil, err
				}
			}
		}
	}
	// pixma searches the network unless its first line forbids it, also without a file.
	pixma := filepath.Join(dir, "pixma.conf")
	lines, err := configLines(pixma)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	if err := writeLines(pixma, append([]string{"networking=no"}, lines...)); err != nil {
		return nil, err
	}
	skipped := []string{}
	if len(backends) == 0 {
		slices.Sort(enabled)
		for _, name := range slices.Compact(enabled) {
			if slices.Contains(localBackends, name) {
				backends = append(backends, name)
			} else {
				skipped = append(skipped, name)
			}
		}
	}
	return skipped, writeLines(filepath.Join(dir, "dll.conf"), backends)
}

func extraBackends(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var names []string
	for _, entry := range entries {
		if name := entry.Name(); entry.IsDir() || name[0] == '.' || strings.HasSuffix(name, "~") {
			continue
		}
		lines, err := configLines(filepath.Join(dir, entry.Name()))
		if err != nil {
			return nil, err
		}
		names = append(names, lines...)
	}
	return names, nil
}

// configLines returns the lines of a file of SANE, without comments and empty lines.
func configLines(path string) ([]string, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var lines []string
	for scan := bufio.NewScanner(bytes.NewReader(raw)); scan.Scan(); {
		text, _, _ := strings.Cut(scan.Text(), "#")
		if text = strings.TrimSpace(text); text != "" {
			lines = append(lines, text)
		}
	}
	return lines, nil
}

func writeLines(path string, lines []string) error {
	return os.WriteFile(path, []byte(strings.Join(append(lines, ""), "\n")), 0o600)
}

// usesNetwork reports whether a line of a file of SANE is about the network.
func usesNetwork(line string) bool {
	for _, word := range strings.Fields(line) {
		word = strings.Trim(word, `"`)
		if word == "net" || word == "tcp" || strings.HasPrefix(word, "networking=") || networkDevice(word) {
			return true
		}
	}
	return false
}

// networkDevice reports whether a device name leads to the network or to a scan server.
func networkDevice(name string) bool {
	backend, rest, named := strings.Cut(strings.ToLower(name), ":")
	switch backend {
	case "net", "escl", "airscan", "dell1600n_net":
		return named || name == backend
	case "hpaio":
		return rest == "" || strings.HasPrefix(rest, "/net/")
	case "bjnp", "mfnp", "http", "https":
		return true
	}
	return strings.HasPrefix(rest, "net") || strings.HasPrefix(rest, "tcp") || strings.HasPrefix(rest, "bjnp") ||
		strings.HasPrefix(rest, "mfnp") || strings.Contains(rest, "://")
}
