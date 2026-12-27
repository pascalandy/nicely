package client

import (
	"bytes"
	"net/url"
	"path/filepath"
	"strings"

	"golang.org/x/net/html"

	"github.com/pascalandy/nicely/sdk/platform"
)

// Walk breadth first so cycles and shared targets get one stable archive name.
func crawl(input, output string) ([]page, error) {
	seed, err := resolve(input)
	if err != nil {
		return nil, err
	}
	pages := []page{{path: seed}}
	ids := map[string]int{seed: 0}
	root := filepath.Dir(seed)
	for i := 0; i < len(pages); i++ {
		p := pages[i]
		if platform.CheckDistinctPaths(p.path, output) != nil {
			return nil, ErrUsage
		}
		data, err := bounded(p.path, 2<<20)
		if err != nil {
			return nil, err
		}
		doc, err := html.Parse(bytes.NewReader(data))
		if err != nil {
			return nil, err
		}
		link := func(raw string) (string, error) {
			u, err := url.Parse(raw)
			if err != nil || u.Host != "" || u.User != nil || u.Scheme != "" && u.Scheme != "file" || strings.Contains(u.Path, "\\") {
				return "", nil
			}
			base := &url.URL{Scheme: "file", Path: p.path}
			path := base.ResolveReference(u).Path
			ext := strings.ToLower(filepath.Ext(path))
			if ext != ".html" && ext != ".htm" {
				return "", nil
			}
			if !filepath.IsLocal(relative(root, path)) {
				return "", nil
			}
			if p.depth >= 2 {
				if id, ok := ids[path]; ok {
					return name(id), nil
				}
				return "", nil
			}
			path, err = resolve(path)
			if err != nil || !filepath.IsLocal(relative(root, path)) {
				return "", ErrUsage
			}
			if id, ok := ids[path]; ok {
				return name(id), nil
			}
			if len(pages) >= maxPages {
				return "", ErrUsage
			}
			ids[path] = len(pages)
			pages = append(pages, page{path: path, depth: p.depth + 1})
			return name(ids[path]), nil
		}
		if err = staticLinks(doc, link); err != nil {
			return nil, err
		}
		var buf bytes.Buffer
		if err = html.Render(&buf, doc); err != nil {
			return nil, err
		}
		pages[i].content = buf.Bytes()
	}
	return pages, nil
}

func relative(root, path string) string {
	rel, err := filepath.Rel(root, path)
	if err != nil {
		return ""
	}
	return rel
}

// Only generated links reach the native crawler. Drop active content, resource
// attributes and foreign namespaces before Chromium opens the private copies.
func staticLinks(n *html.Node, link func(string) (string, error)) error {
	for child := n.FirstChild; child != nil; {
		next := child.NextSibling
		if child.Type == html.ElementNode {
			switch child.Data {
			case "script", "style", "base", "meta", "link", "iframe", "frame", "object", "embed", "template", "noscript", "textarea", "xmp", "noembed", "noframes", "plaintext":
				n.RemoveChild(child)
				child = next
				continue
			}
			if child.Namespace != "" {
				n.RemoveChild(child)
				child = next
				continue
			}
			attrs := child.Attr
			child.Attr = nil
			if child.Data == "a" {
				for _, a := range attrs {
					if a.Key != "href" {
						continue
					}
					dst, err := link(a.Val)
					if err != nil {
						return err
					}
					if dst != "" {
						child.Attr = []html.Attribute{{Key: "href", Val: dst}}
					}
					break
				}
			}
		}
		if err := staticLinks(child, link); err != nil {
			return err
		}
		child = next
	}
	return nil
}
