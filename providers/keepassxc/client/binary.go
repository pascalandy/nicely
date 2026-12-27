package client

import (
	"crypto/rand"
	"crypto/sha256"
	"io"
	"os"
	"strings"
)

// KDBX 4 XML omits the bytes. KeePassXC converts invalid UTF-8 on stdout, so hash a private file instead.
func (c *Client) completeFiles(t *tree, path, pass string) error {
	view := t
	staged := c.scratch + ".kdbx"
	for _, id := range t.Order {
		n := t.Nodes[id]
		if n.Files == "" {
			continue
		}
		for _, name := range strings.Split(n.Files, "\x00") {
			key := "Binary/" + name
			if _, ok := t.Visible[id][key]; ok {
				continue
			}
			entry := "/" + n.Path
			for range t.Order {
				if view.find(entry, false) == id {
					break
				}
				if view == t {
					defer func() { _ = os.Remove(staged) }()
					if err := copyDatabase(path, staged); err != nil {
						return err
					}
					path = staged
				}
				next, err := c.revealNext(view, path, pass, entry)
				if err != nil {
					return err
				}
				view = next
			}
			if view.find(entry, false) != id {
				return broken
			}
			digest, err := c.attachmentDigest(path, pass, entry, name)
			if err != nil {
				return err
			}
			t.Visible[id][key] = digest
		}
	}
	return nil
}

func (c *Client) attachmentDigest(path, pass, entry, name string) (string, error) {
	defer func() { _ = os.Remove(c.scratch) }()
	if _, err := c.run(pass, "attachment-export", "-q", "--", path, entry, name, c.scratch); err != nil {
		return "", err
	}
	file, err := os.Open(c.scratch)
	if err != nil {
		return "", broken
	}
	hash := sha256.New()
	_, err = io.Copy(hash, file)
	if file.Close() != nil || err != nil {
		return "", broken
	}
	return string(hash.Sum(nil)), nil
}

// Only rename on the private copy. Check the UUID after each edit so a
// different lookup order cannot assign another entry's bytes to this one.
func (c *Client) revealNext(view *tree, path, pass, entry string) (*tree, error) {
	first := view.find(entry, false)
	if first == "" {
		return nil, broken
	}
	title := rand.Text()
	if _, err := c.run(pass, "edit", "-t", title, "--", path, entry); err != nil {
		return nil, err
	}
	next, err := c.readTree(path, pass)
	if err != nil {
		return nil, err
	}
	expected := view.Places[first]
	expected.Title = title
	if next.Places[first] != expected || next.Nodes[first].Path == view.Nodes[first].Path {
		return nil, broken
	}
	return next, nil
}
