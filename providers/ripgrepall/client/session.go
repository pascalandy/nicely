package client

import (
	"cmp"
	"compress/gzip"
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
	"golang.org/x/sys/unix"
)

// session is one private folder and the calls that use it.
type session struct {
	ctx      context.Context
	call     provider.Call
	manifest []byte
	dir      string
	input    string
	single   bool
}

// open checks the input and the programs, then makes the private folder. The caller runs the returned function at the end.
func (c Client) open(ctx context.Context, call provider.Call, path string, programs ...string) (*session, func(), error) {
	s := &session{ctx: ctx, call: call, manifest: c.Manifest, input: path}
	if path != "" {
		var err error
		if s.single, err = checkPath(path); err != nil {
			return nil, nil, err
		}
	}
	for _, name := range programs {
		if _, problem := wrap.Check(ctx, call, wrap.Program{Name: name, Manifest: c.Manifest}); problem != nil {
			return nil, nil, &WrapError{*problem}
		}
	}
	dir, err := os.MkdirTemp("", "ncly-rga-")
	if err != nil {
		return nil, nil, err
	}
	s.dir = dir
	done := func() { _ = os.RemoveAll(dir) }
	for name, text := range map[string]string{"config.json": "{}", "empty": ""} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			done()
			return nil, nil, err
		}
	}
	return s, done, nil
}

// checkPath accepts a regular file or a folder that the user can read. single is true for a file.
func checkPath(path string) (single bool, err error) {
	info, err := os.Stat(path)
	if err != nil {
		return false, &PathError{path}
	}
	if !info.IsDir() {
		if platform.CheckRegularInput(path) != nil {
			return false, &PathError{path}
		}
		return true, nil
	}
	if unix.Access(path, unix.R_OK|unix.X_OK) != nil {
		return false, &PathError{path}
	}
	return false, nil
}

func (s *session) exec(name string, args ...string) (wrap.Ended, error) {
	if name == "rga" {
		// ripgrep-all 0.10.10 cannot decompress with --rga-no-cache, so its database is private.
		args = append([]string{"--rga-config-file=" + s.dir + "/config.json", "--rga-cache-path=" + s.dir + "/cache", "--no-config"}, args...)
	}
	end, problem := wrap.Exec(s.ctx, s.call, wrap.Program{
		Name: name, Args: args, Manifest: s.manifest, Input: s.input, Timeout: 10 * time.Minute, OutputLimit: 16_000_000,
		Env: map[string]string{"HOME": s.dir, "XDG_CONFIG_HOME": s.dir, "XDG_CACHE_HOME": s.dir, "LC_ALL": "C", "RIPGREP_CONFIG_PATH": "", "RGA_CONFIG": "{}"},
	})
	if problem != nil {
		return end, &WrapError{*problem}
	}
	return end, nil
}

// prepareCache makes the database of ripgrep-all with one tiny file. In a new cache, two extractions at once can fail (sources/damage.txt).
func (s *session) prepareCache() error {
	if s.single {
		return nil
	}
	path := s.dir + "/first.gz"
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	z := gzip.NewWriter(f)
	_, err = z.Write([]byte("first\n"))
	if err = errors.Join(err, z.Close(), f.Close()); err != nil {
		return err
	}
	end, err := s.exec("rga", "--quiet", "--regexp=first", "--", path)
	if err == nil && end.Exit != 0 {
		err = &WrapError{end.Failed()}
	}
	return err
}

// collect runs one call on the input. An error about some files of a folder leaves the results of the others.
func (s *session) collect(decode decoder, args ...string) (Found, error) {
	end, err := s.exec("rga", args...)
	if err != nil {
		return Found{}, err
	}
	var skipped []Skip
	if len(end.Stderr) > 0 {
		var ok bool
		if skipped, ok = skips(string(end.Stderr)); !ok {
			return Found{}, &WrapError{end.Failed()}
		}
	}
	if end.Exit > 2 || end.Exit == 2 && len(skipped) == 0 {
		return Found{}, &WrapError{end.Failed()}
	}
	if s.single && len(skipped) > 0 {
		return Found{}, &UnreadableError{skipped[0]}
	}
	found, ok := decode(string(end.Stdout), end.Exit)
	if !ok {
		return Found{}, &WrapError{end.Malformed()}
	}
	found.Skipped = skipped
	// ripgrep works on several files at once, so its order changes from one call to the next.
	slices.SortStableFunc(found.Entries, func(a, b Entry) int { return cmp.Compare(a.Path, b.Path) })
	slices.SortStableFunc(found.Skipped, func(a, b Skip) int { return cmp.Compare(a.Path, b.Path) })
	return found, nil
}

// addCutVideos moves the Matroska files that end too early to the skipped files. ripgrep-all reads them up to the cut and says nothing.
func (s *session) addCutVideos(found *Found) error {
	videos := []string{s.input}
	if !s.single {
		// A pattern for the names here would also bring back the files that .gitignore leaves out.
		list, err := s.collect(rest, "--files", "--null", "--", platform.FileArg(s.input))
		if err != nil {
			return err
		}
		videos = nil
		for _, e := range list.Entries {
			videos = append(videos, e.raw)
		}
	}
	for _, path := range videos {
		name := shown(path)
		known := slices.ContainsFunc(found.Skipped, func(x Skip) bool { return x.Path == name })
		if known || !slices.Contains([]string{".mkv", ".webm"}, strings.ToLower(filepath.Ext(path))) {
			continue
		}
		end, err := s.exec("ffmpeg", "-nostdin", "-v", "error", "-i", "file:"+path, "-map", "0", "-c", "copy", "-f", "null", "-")
		if err != nil {
			return err
		}
		if reason := videoDamage(end.Exit, string(end.Stderr)); reason != "" {
			found.Skipped = append(found.Skipped, Skip{name, reason})
		}
	}
	slices.SortStableFunc(found.Skipped, func(a, b Skip) int { return cmp.Compare(a.Path, b.Path) })
	return nil
}
