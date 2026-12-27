package client

import (
	"maps"
	"slices"
	"sort"
	"strings"
)

func splitName(s string) (string, string) {
	s = strings.Trim(s, "/")
	i := strings.LastIndexByte(s, '/') + 1
	return s[:i], s[i:]
}

func (t *tree) child(parent, title string, group bool) string {
	for _, id := range t.Order {
		if t.Nodes[id].Group == group && t.Places[id] == (place{parent, title}) {
			return id
		}
	}
	return ""
}

func (c *Client) checkTarget(t *tree) error {
	a := c.args
	var dir, title string
	switch c.job {
	case "edit", "mv":
		id := t.find(a[1], false)
		if id == "" {
			return Failure{Missing}
		}
		if c.job == "edit" {
			if t.child(t.Places[id].Parent, a[2], false) != "" {
				return Failure{Collision}
			}
			return nil
		}
		dir, title = a[2], t.Places[id].Title
	case "add", "mkdir":
		dir, title = splitName(a[1])
	default:
		return nil
	}
	parent := t.find(dir, true)
	if strings.Trim(dir, "/") != "" && parent == "" {
		return Failure{Missing}
	}
	if t.child(parent, title, c.job == "mkdir") != "" {
		return Failure{Collision}
	}
	return nil
}

func (c *Client) verifyChange(before, after *tree) bool {
	a := c.args
	expected := maps.Clone(before.Nodes)
	if c.job == "import" {
		return maps.Equal(expected, after.Nodes) && sameFiles(before, after)
	}
	if c.job == "db-edit" {
		return maps.Equal(expected, after.Nodes) && sameVisible(before, after)
	}
	if c.job == "merge" {
		other, err := c.snapshot(a[1], c.password)
		if err != nil {
			return false
		}
		return merged(before, other, after)
	}
	path := strings.Trim(a[1], "/")
	if c.job == "add" || c.job == "mkdir" {
		group := c.job == "mkdir"
		dir, title := splitName(path)
		id := after.child(before.find(dir, true), title, group)
		n := after.Nodes[id]
		if _, exists := before.Nodes[id]; exists || id == "" || (!group && n.Password == "") {
			return false
		}
		expected[id] = n
		return maps.Equal(expected, after.Nodes)
	}
	id := before.find(a[1], c.job == "rmdir")
	if id == "" {
		return false
	}
	n := expected[id]
	position := before.Places[id]
	switch c.job {
	case "edit":
		position.Title = a[2]
	case "mv":
		position.Parent = before.find(a[2], true)
	case "rm", "rmdir":
		return removed(before, after, id)
	case "attachment-import", "attachment-rm":
		var files []string
		if n.Files != "" {
			files = strings.Split(n.Files, "\x00")
		}
		i := slices.Index(files, a[2])
		if c.job == "attachment-import" {
			if i >= 0 {
				return false
			}
			files = append(files, a[2])
			sort.Strings(files)
		} else {
			if i < 0 {
				return false
			}
			files = slices.Delete(files, i, i+1)
		}
		n.Files = strings.Join(files, "\x00")
	default:
		return false
	}
	if c.job == "edit" || c.job == "mv" {
		if after.Places[id] != position {
			return false
		}
		n.Path = position.Title
		if position.Parent != "" {
			n.Path = before.Nodes[position.Parent].Path + "/" + position.Title
		}
	}
	expected[id] = n
	return maps.Equal(expected, after.Nodes)
}

// merged checks each item of a merge. KeePassXC takes the place and the content of an item separately.
// Each of them must come from one of the two databases. An item leaves only when one database records its deletion.
func merged(one, two, after *tree) bool {
	for id, n := range after.Nodes {
		p := after.Places[id]
		var parent, title, content bool
		for _, t := range []*tree{one, two} {
			old, ok := t.Nodes[id]
			if !ok || old.Group != n.Group {
				continue
			}
			parent = parent || t.Places[id].Parent == p.Parent
			title = title || t.Places[id].Title == p.Title
			content = content || old.Password == n.Password && old.Files == n.Files
		}
		if !parent || !title || !content || !validFields(one, two, after, id) {
			return false
		}
	}
	for _, t := range []*tree{one, two} {
		for id := range t.Nodes {
			if _, ok := after.Nodes[id]; !ok && !one.Deleted[id] && !two.Deleted[id] {
				return false
			}
		}
	}
	return true
}

// Paths can repeat after a merge. Only the parent chain identifies a subtree.
func (t *tree) inside(id, ancestor string) bool {
	if ancestor == "" {
		return false
	}
	for parent := t.Places[id].Parent; parent != ""; parent = t.Places[parent].Parent {
		if parent == ancestor {
			return true
		}
	}
	return false
}

func removed(before, after *tree, id string) bool {
	expected := maps.Clone(before.Places)
	_, moved := after.Nodes[id]
	if moved {
		bin := after.Bin
		if !after.Nodes[bin].Group || before.Places[id].Parent == bin || after.Places[id].Parent != bin {
			return false
		}
		if _, exists := before.Nodes[bin]; !exists {
			expected[bin] = after.Places[bin]
		}
		p := expected[id]
		p.Parent = bin
		expected[id] = p
	}
	for key, old := range before.Nodes {
		if !moved && (key == id || before.inside(key, id)) {
			delete(expected, key)
			continue
		}
		// Places determine the rendered path, which can change for every descendant.
		current, ok := after.Nodes[key]
		if !ok || old.Group != current.Group || old.Files != current.Files || old.Password != current.Password {
			return false
		}
	}
	return maps.Equal(expected, after.Places)
}
