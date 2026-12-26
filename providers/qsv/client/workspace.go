package client

import (
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// workspace is a private folder. qsv writes its caches beside an input, even through a link, so each input is copied there.
type workspace struct{ dir string }

func newWorkspace() (*workspace, error) {
	dir, err := os.MkdirTemp("", "ncly-qsv-")
	if err != nil {
		return nil, err
	}
	w := &workspace{}
	if w.dir, err = filepath.Abs(dir); err != nil {
		return nil, err
	}
	for _, name := range []string{"tmp", "cache", "out"} {
		if err := os.Mkdir(filepath.Join(w.dir, name), 0o700); err != nil {
			_ = w.close()
			return nil, err
		}
	}
	return w, nil
}

func (w *workspace) close() error { return os.RemoveAll(w.dir) }

func (w *workspace) path(parts ...string) string {
	return filepath.Join(append([]string{w.dir}, parts...)...)
}

// deadProxy refuses each connection, so a script, a schema, or a template cannot download anything.
const deadProxy = "http://127.0.0.1:9"

// environment removes each QSV_ variable of the caller, and the .env file of the current folder, which can change any result.
func (w *workspace) environment(keepCache, keepHome bool) map[string]string {
	env := map[string]string{}
	for _, entry := range os.Environ() {
		if name, _, _ := strings.Cut(entry, "="); strings.HasPrefix(name, "QSV_") {
			env[name] = ""
		}
	}
	for name, value := range map[string]string{
		"QSV_DOTENV_PATH": "<NONE>", "QSV_NO_UPDATE": "1", "QSV_SKIP_FORMAT_CHECK": "1", "QSV_LOG_DIR": w.path("tmp"),
		"QSV_VIZ_NO_COMPRESS": "1", "QSV_VIZ_NO_DAEMON": "1", "QSV_CACHE_DIR": w.path("cache"), "TMPDIR": w.path("tmp"), "LC_ALL": "C.UTF-8",
		"HTTP_PROXY": deadProxy, "HTTPS_PROXY": deadProxy, "ALL_PROXY": deadProxy, "NO_PROXY": "",
		"http_proxy": deadProxy, "https_proxy": deadProxy, "all_proxy": deadProxy, "no_proxy": "",
	} {
		env[name] = value
	}
	if !keepHome {
		// qsv keeps more caches in the home folder, such as those of describegpt.
		env["HOME"] = w.path("cache")
	}
	if keepCache {
		env["QSV_CACHE_DIR"] = os.Getenv("QSV_CACHE_DIR")
	}
	return env
}

// companions are the files that a shapefile needs beside it.
var companions = []string{".shx", ".dbf", ".prj", ".cpg"}

// add copies one input into a folder of its own, so two inputs can share a name.
func (w *workspace) add(number int, path string) (string, error) {
	dir := w.path("in" + strconv.Itoa(number))
	if err := os.Mkdir(dir, 0o700); err != nil {
		return "", err
	}
	name := filepath.Join(dir, filepath.Base(path))
	if err := copyFile(path, name); err != nil {
		return "", err
	}
	if ext := filepath.Ext(path); strings.EqualFold(ext, ".shp") {
		for _, other := range companions {
			from := strings.TrimSuffix(path, ext) + other
			if checkInput(from) != nil {
				continue
			}
			if err := copyFile(from, strings.TrimSuffix(name, ext)+other); err != nil {
				return "", err
			}
		}
	}
	return name, nil
}

func copyFile(from, to string) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()
	out, err := os.OpenFile(to, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		return err
	}
	return out.Close()
}

// stage copies each input of the call that qsv reads as data.
func (j *job) stage() error {
	add := func(path string) (string, error) {
		if strings.EqualFold(filepath.Ext(path), ".infile-list") {
			return "", &UsageError{Hint: "input", Detail: path}
		}
		private, err := j.ws.add(len(j.staged), path)
		if err != nil {
			return "", &RuntimeError{Detail: err.Error()}
		}
		j.staged[private] = path
		return private, j.checkWhole(private, path)
	}
	for _, word := range strings.Fields(j.op.Call) {
		name, kind := argument(word)
		if kind != staged {
			continue
		}
		if name == "inputs" {
			for _, path := range j.req.Inputs {
				private, err := add(path)
				if err != nil {
					return err
				}
				j.inputs = append(j.inputs, private)
			}
			continue
		}
		private, err := add(j.req.Args[name])
		if err != nil {
			return err
		}
		j.req.Args[name] = private
	}
	return nil
}
