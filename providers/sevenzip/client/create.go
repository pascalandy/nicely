package client

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/pascalandy/nicely/sdk/platform"
)

// Target is one file to publish.
type Target struct {
	BeforeProbe   func() error // Check the file as it was before the program reported its version.
	Path          string
	Force, DryRun bool
}

// Written says what a write did, or would do in a dry run.
type Written struct {
	Output    string
	Bytes     int64
	Overwrite bool
	Counts    Counts
	Encrypted bool
	Format    string
}

// CreateRequest describes a new archive. An empty Format follows the end of the output name.
type CreateRequest struct {
	Target
	Inputs, Exclude         []string
	Format                  string
	Level                   int
	EncryptNames, KeepLinks bool
	SFX                     bool
}

var formatOf = map[string]string{".7z": "7z", ".zip": "zip", ".tar": "tar", ".wim": "wim", ".gz": "gzip", ".bz2": "bzip2", ".xz": "xz"}

// checksum gives the hexadecimal digits of each checksum file that 7z can write, by the end of its name.
var checksum = map[string]int{
	".crc32": 8, ".crc64": 16, ".xxh64": 16, ".md5": 32, ".sha1": 40, ".sha256": 64, ".sha384": 96, ".sha512": 128, ".sha3-256": 64, ".blake2sp": 64,
}

func isFolder(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

// checkInputs accepts files and folders. With links, it accepts a link that points nowhere, because the archive stores the link.
func checkInputs(paths []string, links bool) error {
	for _, path := range paths {
		if info, err := os.Lstat(path); links && err == nil && info.Mode()&os.ModeSymlink != 0 {
			continue
		}
		if err := checkInput(path, true); err != nil {
			return err
		}
	}
	return nil
}

// destination is an output, with the file that the caller allowed to replace, if any.
type destination struct {
	platform.FileOutput
	force bool
	was   fs.FileInfo
}

// look returns the state of a file before the work, and nil without a file.
func look(path string) fs.FileInfo {
	info, err := os.Lstat(path)
	if err != nil {
		return nil
	}
	return info
}

// unchanged reports whether the output is still the one that look saw.
func (d destination) unchanged() bool {
	if d.was == nil {
		return true
	}
	now := look(d.Path)
	return now != nil && platform.Unchanged(d.was, now)
}

// check refuses an output before the work. A file that another program makes later is not the one that --force allows.
func (t Target) check(was fs.FileInfo, protected ...string) (destination, bool, error) {
	out := destination{platform.FileOutput{Path: t.Path, Replace: t.Force}, t.Force, was}
	for _, path := range protected {
		if err := platform.CheckDistinctPaths(path, t.Path); err != nil {
			return out, false, outputError(t.Path, err)
		}
	}
	if err := out.Check(); err != nil {
		return out, false, outputError(t.Path, err)
	}
	if t.Force && t.BeforeProbe != nil && t.BeforeProbe() != nil {
		return out, false, fail(CodeOutputConflict, t.Path)
	}
	out.Replace = was != nil
	return out, was != nil, nil
}

// publish runs produce on a private file, then publishes the bytes that produce checked.
func publish(out destination, produce func(stage string) error) (int64, error) {
	var want []byte
	n, err := out.Publish(func(stage string) error {
		stage = native(stage)
		if err := produce(stage); err != nil {
			// The private file is gone when the user reads the error, so the error names the output.
			var own *Error
			if errors.As(err, &own) && own.Path == stage {
				own.Path = out.Path
			}
			return err
		}
		f, err := os.Open(stage)
		if err != nil {
			return broken(err.Error())
		}
		defer func() { _ = f.Close() }()
		want, err = digest(f)
		return err
	}, func(r io.Reader) error {
		got, err := digest(r)
		if err == nil && !bytes.Equal(got, want) {
			err = broken("copy of the output")
		}
		// This is the last step before the replacement, so another program has the least time to write between them.
		if err == nil && !out.unchanged() {
			err = platform.ErrOutputChanged
		}
		return err
	})
	if out.force && errors.Is(err, fs.ErrExist) {
		err = platform.ErrOutputChanged
	}
	if err != nil {
		return 0, outputError(out.Path, err)
	}
	return n, nil
}

func digest(r io.Reader) ([]byte, error) {
	h := sha256.New()
	_, err := io.Copy(h, r)
	return h.Sum(nil), err
}

// without leaves the private folder of the output out of an archive of its parent folder.
func without(stage string) string { return "-xr!" + filepath.Base(filepath.Dir(stage)) }

func (c *Client) createArgs(req CreateRequest) []string {
	args := []string{"a", "-sae", "-spd", "-t" + req.Format, fmt.Sprintf("-mx=%d", req.Level)}
	for _, name := range req.Exclude {
		args = append(args, "-xr!"+name)
	}
	if req.KeepLinks {
		args = append(args, "-snl")
	}
	if req.SFX {
		args = append(args, "-sfx")
	}
	if c.password != "" {
		args = append(args, "-p")
		if req.Format == "zip" {
			args = append(args, "-mem=AES256")
		}
	}
	if req.EncryptNames {
		args = append(args, "-mhe=on")
	}
	return args
}

// prepare checks a create without a write, so a dry run refuses what a run refuses.
func (c *Client) prepare(req *CreateRequest) error {
	if req.Format == "" {
		req.Format = formatOf[strings.ToLower(filepath.Ext(req.Path))]
	}
	single := slices.Contains([]string{"gzip", "bzip2", "xz"}, req.Format)
	switch {
	case req.Format == "":
		return usage("format", req.Path)
	case req.Level < 0 || req.Level > 9:
		return usage("level", fmt.Sprint(req.Level))
	case c.password != "" && req.Format != "7z" && req.Format != "zip":
		return usage("encrypt", req.Format)
	case req.Format == "zip" && !c.zipPassword():
		return usage("zip_password", "--password-file")
	case req.EncryptNames && (c.password == "" || req.Format != "7z"):
		return usage("encrypt_names", req.Format)
	case single && (len(req.Inputs) != 1 || isFolder(req.Inputs[0])):
		return usage("single", req.Format)
	}
	for _, name := range req.Exclude {
		if name == "" || strings.ContainsAny(name, "/") {
			return usage("exclude", name)
		}
	}
	return checkInputs(req.Inputs, req.KeepLinks)
}

// Create writes one archive, or one self-extracting program, then decodes it and compares the counts.
func (c *Client) Create(req CreateRequest) (Written, error) {
	if err := c.prepare(&req); err != nil {
		return Written{}, err
	}
	out, overwrite, err := req.check(look(req.Path), req.Inputs...)
	w := Written{Output: req.Path, Overwrite: overwrite, Format: req.Format}
	if err != nil || req.DryRun {
		return w, err
	}
	w.Bytes, err = publish(out, func(stage string) error {
		args := append(c.createArgs(req), without(stage), stage, "--")
		r, err := c.must(req.Path, append(args, operands(req.Inputs)...)...)
		if err != nil {
			return err
		}
		w.Counts, w.Encrypted, err = c.compare(stage, r, req)
		return err
	})
	return w, err
}

// compare decodes a new archive. 7z exits 0 when it ignores a password, so the listing decides whether the files are encrypted.
func (c *Client) compare(stage string, r result, req CreateRequest) (Counts, bool, error) {
	sent, err := added(r.stdout)
	if err != nil {
		return Counts{}, false, err
	}
	if sent.Files+sent.Folders == 0 {
		return Counts{}, false, usage("exclude", req.Path)
	}
	got, err := c.Test(stage)
	if err != nil {
		return Counts{}, false, err
	}
	l, err := c.list(stage)
	if err != nil {
		return Counts{}, false, err
	}
	// A wim gets an entry for each folder above an input. The other formats get none.
	folders := got.Folders == sent.Folders || req.Format == "wim" && got.Folders > sent.Folders
	// A tar gives a link no size, so its bytes differ.
	if got.Files != sent.Files || !folders || !req.KeepLinks && got.Bytes != sent.Bytes {
		return Counts{}, false, broken("content of the new archive")
	}
	if c.password != "" && got.Bytes > 0 && !l.Encrypted() {
		return Counts{}, false, broken("encryption of the new archive")
	}
	if req.EncryptNames {
		var own *Error
		if _, err := (&Client{ctx: c.ctx, path: c.path, env: c.env}).list(stage); !errors.As(err, &own) || own.Code != CodePasswordRequired {
			return Counts{}, false, broken("encryption of the names")
		}
	}
	return got, l.Encrypted(), nil
}

// WriteChecksums writes one line per file. 7z takes the algorithm from the end of the output name.
func (c *Client) WriteChecksums(t Target, inputs []string) (Written, error) {
	digits, ok := checksum[filepath.Ext(t.Path)]
	if !ok {
		return Written{}, usage("checksum", t.Path)
	}
	if err := checkInputs(inputs, false); err != nil {
		return Written{}, err
	}
	out, overwrite, err := t.check(look(t.Path), inputs...)
	w := Written{Output: t.Path, Overwrite: overwrite, Format: filepath.Ext(t.Path)[1:]}
	if err != nil || t.DryRun {
		return w, err
	}
	// A backslash before the hash says that the name holds an escape, such as \n for a line break.
	line := regexp.MustCompile(fmt.Sprintf(`(?m)^\\?[0-9A-Fa-f]{%d}  .+$`, digits))
	w.Bytes, err = publish(out, func(stage string) error {
		args := []string{"a", "-sae", "-spd", "-thash", without(stage), stage, "--"}
		r, err := c.must(t.Path, append(args, operands(inputs)...)...)
		if err != nil {
			return err
		}
		if w.Counts, err = added(r.stdout); err != nil {
			return err
		}
		if w.Counts.Files == 0 {
			return fail(CodeEmptyOutput, t.Path)
		}
		data, err := os.ReadFile(stage)
		if err != nil {
			return broken(err.Error())
		}
		if lines := int64(bytes.Count(data, []byte("\n"))); lines != w.Counts.Files || int64(len(line.FindAll(data, -1))) != lines {
			return broken("lines of the checksum file")
		}
		return nil
	})
	return w, err
}
