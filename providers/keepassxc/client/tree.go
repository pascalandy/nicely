package client

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/base64"
	"encoding/xml"
	"errors"
	"io"
	"os"
	"sort"
	"strings"
)

type Stats struct {
	Entries, Groups, Attachments int
	Changed                      bool
}

type node struct {
	Path, Password, Files string
	Group                 bool
}

// place is the folder and the name of an item. A merge can take each from another database.
type place struct{ Parent, Title string }

type tree struct {
	Nodes   map[string]node
	Places  map[string]place
	Visible map[string]map[string]string
	// Order holds the items as in the XML, because KeePassXC takes the first one of two items with one path.
	Order   []string
	Deleted map[string]bool
	Payload map[string][]byte
	Bin     string
	Stats
}

type (
	attribute  struct{ Key, Value string }
	attachment struct {
		Key   string
		Value struct {
			Ref string `xml:"Ref,attr"`
		}
	}
)

type entry struct {
	Metadata []property `xml:",any"`
	UUID     string
	Fields   []attribute  `xml:"String"`
	Files    []attachment `xml:"Binary"`
	History  []entry      `xml:"History>Entry"`
}

type group struct {
	Metadata   []property `xml:",any"`
	UUID, Name string
	Entries    []entry `xml:"Entry"`
	Groups     []group `xml:"Group"`
}

type database struct {
	XMLName  xml.Name `xml:"KeePassFile"`
	Root     *group   `xml:"Root>Group"`
	Bin      string   `xml:"Meta>RecycleBinUUID"`
	Deleted  []string `xml:"Root>DeletedObjects>DeletedObject>UUID"`
	Binaries []struct {
		ID         string `xml:"ID,attr"`
		Compressed string `xml:"Compressed,attr"`
		Data       string `xml:",chardata"`
	} `xml:"Meta>Binaries>Binary"`
}

// A KDBX 4 export can omit binary payloads. Its tree still identifies items for private comparisons.
func decodeTree(b []byte, strict bool) (*tree, error) {
	var db database
	d := xml.NewDecoder(bytes.NewReader(b))
	if d.Decode(&db) != nil || db.Root == nil || db.Root.UUID == "" {
		return nil, invalid
	}
	for {
		token, err := d.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		text, ok := token.(xml.CharData)
		if err != nil || !ok || len(bytes.TrimSpace(text)) != 0 {
			return nil, invalid
		}
	}
	ids := map[string]bool{}
	payload := map[string][]byte{}
	remaining := int64(64 << 20)
	for _, x := range db.Binaries {
		if x.ID == "" || ids[x.ID] {
			return nil, invalid
		}
		ids[x.ID] = true
		data, err := base64.StdEncoding.DecodeString(x.Data)
		if err != nil {
			return nil, invalid
		}
		if x.Compressed == "True" && len(data) > 0 {
			r, err := gzip.NewReader(bytes.NewReader(data))
			if err != nil {
				return nil, invalid
			}
			data, err = io.ReadAll(io.LimitReader(r, remaining+1))
			if r.Close() != nil || err != nil || len(data) > 64<<20 {
				return nil, invalid
			}
		}
		remaining -= int64(len(data))
		if remaining < 0 {
			return nil, invalid
		}
		payload[x.ID] = data
	}
	t := &tree{Visible: map[string]map[string]string{}, Payload: payload, Nodes: map[string]node{}, Places: map[string]place{}, Deleted: map[string]bool{}, Bin: db.Bin}
	for _, id := range db.Deleted {
		t.Deleted[id] = true
	}
	if !strict {
		ids = nil
	}
	if err := t.walk(*db.Root, "", "", ids); err != nil {
		return nil, err
	}
	return t, nil
}

func (e entry) complete(ids map[string]bool) bool {
	for _, file := range e.Files {
		if !ids[file.Value.Ref] {
			return false
		}
	}
	for _, old := range e.History {
		if !old.complete(ids) {
			return false
		}
	}
	return true
}

func (t *tree) walk(g group, parent, prefix string, ids map[string]bool) error {
	for _, e := range g.Entries {
		if ids != nil && !e.complete(ids) {
			return Failure{Incomplete}
		}
		n, title := node{}, ""
		visible := properties(e.Metadata)
		t.Visible[e.UUID] = visible
		for _, a := range e.Fields {
			switch a.Key {
			case "Title":
				n.Path, title = prefix+a.Value, a.Value
			case "Password":
				n.Password = a.Value
			default:
				visible["String/"+a.Key] = a.Value
			}
		}
		var names []string
		for _, f := range e.Files {
			names = append(names, f.Key)
			if data, ok := t.Payload[f.Value.Ref]; ok {
				sum := sha256.Sum256(data)
				visible["Binary/"+f.Key] = string(sum[:])
			}
		}
		sort.Strings(names)
		if ids != nil {
			for _, f := range e.Files {
				t.Payload[e.UUID+"\x00"+f.Key] = t.Payload[f.Value.Ref]
			}
		}
		n.Files = strings.Join(names, "\x00")
		if _, ok := t.Nodes[e.UUID]; ok || e.UUID == "" {
			return invalid
		}
		t.Nodes[e.UUID], t.Places[e.UUID] = n, place{parent, title}
		t.Order = append(t.Order, e.UUID)
		t.Entries++
		t.Attachments += len(names)
	}
	for _, sub := range g.Groups {
		if _, ok := t.Nodes[sub.UUID]; ok || sub.UUID == "" {
			return invalid
		}
		t.Visible[sub.UUID] = properties(sub.Metadata)
		path := prefix + sub.Name
		t.Nodes[sub.UUID], t.Places[sub.UUID] = node{Group: true, Path: path}, place{parent, sub.Name}
		t.Order = append(t.Order, sub.UUID)
		t.Groups++
		if err := t.walk(sub, sub.UUID, path+"/", ids); err != nil {
			return err
		}
	}
	return nil
}

func (t *tree) find(path string, group bool) string {
	// A bare title searches the whole tree. One leading slash anchors the lookup at the root.
	bare := !group && !strings.Contains(path, "/")
	if group {
		path = strings.Trim(path, "/")
	} else {
		path = strings.TrimPrefix(path, "/")
	}
	for _, id := range t.Order {
		n := t.Nodes[id]
		if n.Group == group && (n.Path == path || bare && t.Places[id].Title == path) {
			return id
		}
	}
	return ""
}

func (c *Client) readTree(path, pass string) (*tree, error) {
	b, err := c.run(pass, "export", "-f", "xml", "--", path)
	if err != nil {
		return nil, err
	}
	t, err := decodeTree(b, c.job == "import")
	if errors.Is(err, Failure{Incomplete}) {
		return nil, err
	}
	if err != nil {
		return nil, broken
	}
	return t, nil
}

func (c *Client) snapshot(path, pass string) (*tree, error) {
	t, err := c.readTree(path, pass)
	if err != nil {
		return nil, err
	}
	if c.job == "merge" || c.job == "db-edit" {
		return t, c.completeFiles(t, path, pass)
	}
	return t, nil
}

// verifyAttachment reads the new attachment back from the staged database, because the XML of a KDBX 4 database holds none.
func (c *Client) verifyAttachment(path string) error {
	copied := path + ".attachment"
	defer func() { _ = os.Remove(copied) }()
	if _, err := c.run(c.password, "attachment-export", "--", path, c.args[1], c.args[2], copied); err != nil {
		return err
	}
	data, err := os.ReadFile(copied)
	if err != nil {
		return broken
	}
	source, err := os.ReadFile(c.args[3])
	if err != nil || !bytes.Equal(source, data) {
		return broken
	}
	return nil
}

func sameFiles(before, after *tree) bool {
	for key, b := range before.Payload {
		if !strings.ContainsRune(key, 0) {
			continue
		}
		other, ok := after.Payload[key]
		if !ok || !bytes.Equal(b, other) {
			return false
		}
	}
	return true
}
