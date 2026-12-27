package client

import (
	"archive/zip"
	"bytes"
	"context"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

const maxPages = 12

type page struct {
	path    string
	depth   int
	content []byte
}

func name(i int) string { return fmt.Sprintf("%03d.html", i+1) }

func fileURL(path string) string { return (&url.URL{Scheme: "file", Path: path}).String() }

func resolve(path string) (string, error) {
	if strings.HasPrefix(path, "file://") {
		u, err := url.Parse(path)
		if err != nil || u.Host != "" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || !filepath.IsAbs(u.Path) {
			return "", ErrUsage
		}
		path = u.Path
	}
	if !utf8.ValidString(path) || strings.ContainsAny(path, "\r\n\t\\") || strings.HasPrefix(path, "//") || !local(path) {
		return "", ErrUsage
	}
	if !filepath.IsAbs(path) {
		d, err := os.Getwd()
		if err != nil {
			return "", err
		}
		path = d + "/" + path
	}
	return filepath.EvalSymlinks(path)
}

func bounded(path string, limit int64) ([]byte, error) {
	if platform.CheckRegularInput(path) != nil {
		return nil, ErrUsage
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	b, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil || int64(len(b)) > limit || !utf8.Valid(b) {
		return nil, ErrResponse
	}
	return b, nil
}

func plan(call provider.Call) ([]page, error) {
	input, output := call.Args[0], call.Args[1]
	if call.Path == "singlefile crawl" {
		return crawl(input, output)
	}
	b, err := bounded(input, 64<<10)
	if err != nil {
		return nil, err
	}
	var pages []page
	seen := map[string]bool{}
	for _, line := range strings.Split(string(b), "\n") {
		line = strings.TrimSuffix(line, "\r")
		if line == "" {
			continue
		}
		path, err := resolve(line)
		if err != nil || seen[path] || len(pages) >= maxPages || platform.CheckDistinctPaths(path, output) != nil {
			return nil, ErrUsage
		}
		seen[path] = true
		pages = append(pages, page{path: path})
	}
	if len(pages) == 0 {
		return nil, ErrUsage
	}
	return pages, nil
}

func prepare(dir string, pages []page) ([]string, error) {
	if pages[0].content != nil {
		for i, p := range pages {
			if err := os.WriteFile(filepath.Join(dir, name(i)), p.content, 0o600); err != nil {
				return nil, err
			}
		}
		return []string{fileURL(filepath.Join(dir, name(0))), "--crawl-links", "--crawl-max-depth=3", "--filename-template={url-last-segment}.html"}, nil
	}
	var list strings.Builder
	for i, p := range pages {
		fmt.Fprintf(&list, "%s --filename-template=%s\n", fileURL(p.path), name(i))
	}
	path := filepath.Join(dir, "list.txt")
	return []string{"--urls-file=" + path}, os.WriteFile(path, []byte(list.String()), 0o600)
}

func (c Client) archive(ctx context.Context, call provider.Call, dir string, pages []page) ([]byte, error) {
	dir, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	out := filepath.Join(dir, "out")
	if err = os.Mkdir(out, 0o700); err != nil {
		return nil, err
	}
	p := c.program()
	p.Args, err = prepare(dir, pages)
	if err != nil {
		return nil, err
	}
	p.Args = append(p.Args, "--output-directory="+out, "--browser-wait-until=load")
	p.Args = append(p.Args, c.options()...)
	end, problem := wrap.Exec(ctx, call, p)
	if problem != nil {
		return nil, &Failure{*problem}
	}
	if end.Exit != 0 {
		return nil, &Failure{end.Failed()}
	}
	return pack(out, len(pages), call.Path == "singlefile crawl")
}

func pack(dir string, count int, linked bool) ([]byte, error) {
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != count {
		return nil, ErrResponse
	}
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	left := int64(32 << 20)
	for i, e := range entries {
		if e.Name() != name(i) || !e.Type().IsRegular() {
			return nil, ErrResponse
		}
		b, err := bounded(filepath.Join(dir, e.Name()), left)
		if err != nil || !valid(b) {
			return nil, ErrResponse
		}
		left -= int64(len(b))
		if linked {
			// Chromium expands our numbered links to absolute staging URLs.
			// Restore relative links so the extracted archive works anywhere.
			prefix := []byte(`href="` + fileURL(filepath.Dir(dir)+"/"))
			b = bytes.ReplaceAll(b, prefix, []byte(`href="`))
			if bytes.Contains(b, []byte(`href="file:`)) {
				return nil, ErrResponse
			}
		}
		w, err := z.Create(e.Name())
		if err != nil {
			return nil, err
		}
		if _, err = w.Write(b); err != nil {
			return nil, err
		}
	}
	if err = z.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
