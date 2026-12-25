package client

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/pascalandy/nicely/sdk/platform"
)

// maxFiles bounds one call, so its arguments and its answer stay readable.
const maxFiles = 1000

// expand replaces each folder with its PNG files, by the rule of oxipng: the extension .png or .apng.
// The provider lists the files itself, so it checks every one before oxipng starts. It follows no link in a folder.
func expand(paths []string, recursive bool) ([]string, error) {
	var files []string
	for _, path := range paths {
		info, err := os.Stat(path)
		if err != nil {
			return nil, mapInput(path, err)
		}
		if !info.IsDir() {
			files = append(files, path)
			continue
		}
		if !recursive {
			return nil, invalid("folder", "%s is a folder", path)
		}
		found := len(files)
		if err := walk(strings.TrimRight(path, "/")+"/", &files); err != nil {
			return nil, err
		}
		if len(files) == found {
			return nil, invalid("empty", "%s holds no PNG file", path)
		}
	}
	if len(files) > maxFiles {
		return nil, invalid("many", "the call names %d files, and the limit is %d", len(files), maxFiles)
	}
	return files, nil
}

// walk adds the images below a folder. It joins the names as text, because filepath.WalkDir
// shortens "link/.." without following the link, and so enters another folder.
func walk(folder string, files *[]string) error {
	entries, err := os.ReadDir(folder)
	if err != nil {
		return mapInput(folder, err)
	}
	for _, entry := range entries {
		name := folder + entry.Name()
		switch {
		case entry.IsDir():
			if err := walk(name+"/", files); err != nil {
				return err
			}
		case entry.Type().IsRegular() && slices.Contains([]string{".png", ".apng"}, strings.ToLower(filepath.Ext(name))):
			*files = append(*files, name)
		}
	}
	return nil
}

// source is one checked input. was is its state when the client read it.
type source struct {
	path string
	was  fs.FileInfo
	size int64
}

// inspect checks that each input is a distinct regular file.
func inspect(paths []string) ([]source, error) {
	list := make([]source, 0, len(paths))
	for _, path := range paths {
		if err := platform.CheckRegularInput(path); err != nil {
			return nil, mapInput(path, err)
		}
		info, err := os.Stat(path)
		if err != nil {
			return nil, mapInput(path, err)
		}
		for _, other := range list {
			if os.SameFile(other.was, info) {
				return nil, invalid("twice", "%s and %s are the same file", other.path, path)
			}
		}
		list = append(list, source{path: path, was: info, size: info.Size()})
	}
	return list, nil
}

// slurp reads a file up to the limit of the call.
func slurp(path string, limit int64) ([]byte, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = file.Close() }()
	data, err := io.ReadAll(io.LimitReader(file, limit+1))
	if err == nil && int64(len(data)) > limit {
		err = errLarge
	}
	return data, err
}

// load reads and decodes an input, then writes a private copy for oxipng.
func (s *session) load(in *source, private string, o Options) error {
	data, err := slurp(in.path, o.MaxRawSize)
	if err != nil && !errors.Is(err, errLarge) {
		return mapInput(in.path, err)
	}
	var p *picture
	if err == nil {
		p, err = read(data, o.Fix, o.MaxRawSize)
	}
	switch {
	case errors.Is(err, errLarge):
		return &PathError{CodeTooLarge, in.path}
	case errors.Is(err, errChecksum):
		return &PathError{CodeBadChecksum, in.path}
	case err != nil:
		return &PathError{CodeInvalidPNG, in.path}
	}
	if err := o.fits(in.path, p); err != nil {
		return err
	}
	in.size = int64(len(data))
	return os.WriteFile(private, data, 0o600)
}
