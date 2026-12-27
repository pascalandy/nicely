package client

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"image/jpeg"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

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

func readableJPEG(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer func() { _ = f.Close() }()
	_, err = jpeg.Decode(f)
	return err == nil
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
	if e.Exit != 0 || len(e.Stderr) != 0 || json.Unmarshal(e.Stdout, &rows) != nil || len(rows) != len(files) {
		return nil, failure(call, contract.Runtime)
	}
	seen := map[string]bool{}
	for _, r := range rows {
		if _, ok := files[r.SourceFile]; !ok || seen[r.SourceFile] {
			return nil, failure(call, contract.Runtime)
		}
		seen[r.SourceFile] = true
		if r.Warning != "" || r.Error != "" || (!strings.HasPrefix(r.MIMEType, "image/") && !strings.HasPrefix(r.MIMEType, "video/")) || (r.MIMEType == "image/jpeg" && !readableJPEG(r.SourceFile)) {
			return nil, failure(call, contract.UsageInvalid)
		}
	}
	return files, nil
}

// Phockup 1.13 writes progress to stderr, including skipped inputs (sources/trial.txt).
func parse(log, dst string, files inventory) ([]Copy, bool) {
	copies := []Copy{}
	seen, targets := map[string]bool{}, map[string]bool{}
	processed := false
	for line := range strings.Lines(log) {
		_, body, ok := strings.Cut(strings.TrimSuffix(line, "\n"), " - [INFO] - ")
		if !ok {
			if strings.Contains(line, " - [WARNING] - Dry-run phockup ") || strings.Contains(line, " - [WARNING] - Output directory '") {
				continue
			}
			return nil, false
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
			return nil, false
		}
		seen[from] = true
		if strings.HasPrefix(to, from+" skipped: date ") && (strings.Contains(to, " is older than --from-date ") || strings.Contains(to, " is newer than --to-date ")) {
			continue
		}
		rel, ok := strings.CutPrefix(to, dst+"/")
		if !ok || !filepath.IsLocal(rel) || filepath.Clean(rel) != rel || !strings.Contains(rel, "/") || targets[to] {
			return nil, false
		}
		targets[to] = true
		copies = append(copies, Copy{from, to})
	}
	summary := fmt.Sprintf(" - [INFO] - Would have copied %d files.\n", len(copies))
	return copies, processed && len(seen) == len(files) && (len(copies) == 0 || strings.HasSuffix(log, summary))
}

func verify(stage, dst string, copies []Copy, files inventory) bool {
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
	err := filepath.WalkDir(stage, func(path string, d fs.DirEntry, err error) error {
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
