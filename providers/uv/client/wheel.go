package client

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/pascalandy/nicely/sdk/platform"
)

var wheelName = regexp.MustCompile("^([a-z][a-z0-9_]*)-([0-9]+([.][0-9]+)*)-(py2[.])?py3-none-any[.]whl$")

// wheel retains only an inert pure-Python archive. Never load its modules.
type wheel struct {
	file, requirement, metadata string
	data                        []byte
	files                       map[string][32]byte
}

func loadWheel(input string) (wheel, bool) {
	w := wheel{file: filepath.Base(input), files: map[string][32]byte{}}
	match := wheelName.FindStringSubmatch(w.file)
	if match == nil || platform.CheckRegularInput(input) != nil {
		return w, false
	}
	f, err := os.Open(input)
	if err != nil {
		return w, false
	}
	defer func() { _ = f.Close() }()
	const limit = 32 << 20
	w.data, err = io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil || len(w.data) > limit {
		return w, false
	}
	z, err := zip.NewReader(bytes.NewReader(w.data), int64(len(w.data)))
	if err != nil {
		return w, false
	}
	w.requirement = strings.ReplaceAll(match[1], "_", "-") + "==" + match[2]
	info := match[1] + "-" + match[2] + ".dist-info/"
	w.metadata = info + "METADATA"
	remaining := int64(limit)
	for _, entry := range z.File {
		n := entry.Name
		if entry.FileInfo().IsDir() && fs.ValidPath(strings.TrimSuffix(n, "/")) {
			continue
		}
		first := strings.ToLower(strings.SplitN(n, "/", 2)[0])
		if first == "sitecustomize.py" || first == "usercustomize.py" || first == "sitecustomize" || first == "usercustomize" {
			return w, false
		}
		if !fs.ValidPath(n) || strings.Contains(n, "\\") || !entry.Mode().IsRegular() || (!strings.HasPrefix(n, info) && !strings.HasPrefix(n, match[1]+"/") && n != match[1]+".py") || strings.HasSuffix(n, ".pth") || strings.HasSuffix(n, "entry_points.txt") {
			return w, false
		}
		if _, duplicate := w.files[n]; duplicate {
			return w, false
		}
		r, err := entry.Open()
		if err != nil {
			return w, false
		}
		b, err := io.ReadAll(io.LimitReader(r, remaining+1))
		_ = r.Close()
		remaining -= int64(len(b))
		if err != nil || remaining < 0 {
			return w, false
		}
		w.files[n] = sha256.Sum256(b)
	}
	_, ok := w.files[w.metadata]
	return w, ok
}

func (w wheel) stage(dir string) error {
	if err := os.WriteFile(filepath.Join(dir, w.file), w.data, 0o600); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "requirements.in"), []byte(w.requirement+"\n"), 0o600)
}

func (w wheel) verified(dir string) bool {
	for n, digest := range w.files {
		if strings.HasSuffix(n, ".dist-info/RECORD") {
			continue
		}
		b, err := os.ReadFile(filepath.Join(dir, n))
		if err != nil || sha256.Sum256(b) != digest {
			return false
		}
	}
	return true
}

func (w wheel) compiled(b []byte) bool {
	return strings.HasPrefix(string(b), w.requirement+" ") && strings.Contains(string(b), fmt.Sprintf("--hash=sha256:%x", sha256.Sum256(w.data)))
}

// Resolve against private copies so a later change to the wheelhouse cannot inject startup files.
func stageWheels(dir string) error {
	target := filepath.Join(dir, "wheels")
	if err := os.Mkdir(target, 0o700); err != nil {
		return err
	}
	entries, err := os.ReadDir("wheels")
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if !strings.HasSuffix(entry.Name(), ".whl") {
			continue
		}
		w, ok := loadWheel(filepath.Join("wheels", entry.Name()))
		if !ok || entry.Type()&fs.ModeSymlink != 0 {
			return fs.ErrInvalid
		}
		if err := os.WriteFile(filepath.Join(target, w.file), w.data, 0o600); err != nil {
			return err
		}
	}
	return nil
}
