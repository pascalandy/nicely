package client

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"image/jpeg"
	"image/png"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

type (
	digest    [sha256.Size]byte
	inventory map[string]digest
)

func hash(path string) (sum digest, err error) {
	f, err := os.Open(path)
	if err != nil {
		return sum, err
	}
	defer func() { _ = f.Close() }()
	h := sha256.New()
	n, err := io.Copy(h, f)
	if n == 0 || err != nil {
		return sum, fs.ErrInvalid
	}
	copy(sum[:], h.Sum(nil))
	return sum, nil
}

func readable(path, mime string) bool {
	if mime != "image/png" && mime != "image/jpeg" {
		return strings.HasPrefix(mime, "image/") || strings.HasPrefix(mime, "video/")
	}
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer func() { _ = f.Close() }()
	if mime == "image/png" {
		_, err = png.Decode(f)
		return err == nil
	}
	// jpeg.Decode stops at EOI and otherwise accepts trailing junk.
	if _, err = jpeg.Decode(f); err != nil {
		return false
	}
	if _, err = f.Seek(-2, io.SeekEnd); err != nil {
		return false
	}
	var end [2]byte
	_, err = io.ReadFull(f, end[:])
	return err == nil && end == [2]byte{0xff, 0xd9}
}

func inspect(ctx context.Context, call provider.Call, p wrap.Program, src string) (inventory, *contract.Outcome) {
	files := inventory{}
	p.Name = "exiftool"
	p.Args = []string{"-q", "-j", "-MIMEType", "-Warning", "-Error"}
	err := filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil || !safe(path) {
			return fs.ErrInvalid
		}
		if d.IsDir() {
			return nil
		}
		if !d.Type().IsRegular() || platform.CheckRegularInput(path) != nil {
			return fs.ErrInvalid
		}
		sum, err := hash(path)
		if err != nil {
			return err
		}
		files[path] = sum
		p.Args = append(p.Args, path)
		return nil
	})
	if err != nil || len(files) == 0 {
		return nil, failure(call, contract.UsageInvalid)
	}
	e, problem := wrap.Exec(ctx, call, p)
	if problem != nil {
		return nil, problem
	}
	var rows []struct{ SourceFile, MIMEType, Warning, Error string }
	if (e.Exit != 0 && e.Exit != 1) || len(e.Stderr) != 0 || json.Unmarshal(e.Stdout, &rows) != nil || len(rows) != len(files) {
		return nil, failure(call, contract.Runtime)
	}
	seen := map[string]bool{}
	hasError := false
	for _, r := range rows {
		if _, ok := files[r.SourceFile]; !ok || seen[r.SourceFile] {
			return nil, failure(call, contract.Runtime)
		}
		seen[r.SourceFile] = true
		hasError = hasError || r.Error != ""
	}
	// ExifTool exits 1 for a file error reported in an otherwise complete JSON response.
	if e.Exit != 0 && !hasError {
		return nil, failure(call, contract.Runtime)
	}
	for _, r := range rows {
		if r.Warning != "" || r.Error != "" || !readable(r.SourceFile, r.MIMEType) {
			return nil, failure(call, contract.UsageInvalid)
		}
	}
	return files, nil
}

// Phockup 1.13 writes progress to stderr, including skipped inputs (sources/trial.txt).
func parse(log, dst string, files inventory) ([]Copy, contract.Code) {
	copies := []Copy{}
	seen, targets := map[string]bool{}, map[string]bool{}
	processed, collision := false, false
	for line := range strings.Lines(log) {
		_, body, ok := strings.Cut(strings.TrimSuffix(line, "\n"), " - [INFO] - ")
		if !ok {
			if strings.Contains(line, " - [WARNING] - Dry-run phockup ") || strings.Contains(line, " - [WARNING] - Output directory '") {
				continue
			}
			return nil, contract.Runtime
		}
		if strings.HasPrefix(body, fmt.Sprintf("Processed %d files in ", len(files))) {
			processed = true
			continue
		}
		if strings.HasPrefix(body, "Would have copied ") {
			continue
		}
		from, to, ok := strings.Cut(body, " => ")
		if _, exists := files[from]; !ok || !exists || seen[from] {
			return nil, contract.Runtime
		}
		seen[from] = true
		if strings.HasPrefix(to, from+" skipped: date ") && (strings.Contains(to, " is older than --from-date ") || strings.Contains(to, " is newer than --to-date ")) {
			continue
		}
		rel, ok := strings.CutPrefix(to, dst+"/")
		if !ok || !filepath.IsLocal(rel) || filepath.Clean(rel) != rel || !strings.Contains(rel, "/") {
			return nil, contract.Runtime
		}
		collision = collision || targets[to]
		targets[to] = true
		copies = append(copies, Copy{from, to})
	}
	summary := fmt.Sprintf(" - [INFO] - Would have copied %d files.\n", len(copies))
	if !processed || len(seen) != len(files) || (len(copies) != 0 && !strings.HasSuffix(log, summary)) {
		return nil, contract.Runtime
	}
	if collision {
		return nil, Collision
	}
	return copies, ""
}

func verify(stage, dst string, copies []Copy, files inventory) bool {
	// Measure the effective file mode without changing the process-wide umask.
	probe := filepath.Join(filepath.Dir(stage), "mode")
	f, err := os.OpenFile(probe, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o666)
	if err != nil || f.Close() != nil {
		return false
	}
	mask, err := os.Stat(probe)
	if err != nil {
		return false
	}
	expected := inventory{}
	folders := map[string]bool{stage: true}
	var unused []string
	for _, c := range copies {
		target := stage + strings.TrimPrefix(c.Destination, dst)
		expected[target] = files[c.Source]
		for dir := filepath.Dir(target); dir != stage; dir = filepath.Dir(dir) {
			folders[dir] = true
		}
	}
	err = filepath.WalkDir(stage, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if !folders[path] {
				unused = append(unused, path)
			}
			return nil
		}
		want, ok := expected[path]
		if !ok || !d.Type().IsRegular() {
			return fs.ErrInvalid
		}
		got, err := hash(path)
		if err != nil || got != want {
			return fs.ErrInvalid
		}
		// copy2 restores permissions. Never chmod a link to an original.
		info, err := d.Info()
		if err != nil {
			return err
		}
		stat, ok := info.Sys().(*syscall.Stat_t)
		if !ok || stat.Nlink != 1 || os.Chmod(path, info.Mode().Perm()&mask.Mode().Perm()) != nil {
			return fs.ErrInvalid
		}
		delete(expected, path)
		return nil
	})
	if err != nil || len(expected) != 0 {
		return false
	}
	// Phockup creates empty date folders even for files outside the requested range.
	for _, dir := range slices.Backward(unused) {
		if os.Remove(dir) != nil {
			return false
		}
	}
	return true
}
