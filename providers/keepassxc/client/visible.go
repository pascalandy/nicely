package client

import (
	"encoding/base64"
	"encoding/binary"
	"encoding/xml"
	"maps"
	"sort"
	"strings"
	"time"
)

// Keep custom fields and nested settings. Ignore history and bookkeeping that can change when saving a copy.
type property struct {
	XMLName  xml.Name
	Text     string     `xml:",chardata"`
	Children []property `xml:",any"`
}

func properties(fields []property) map[string]string {
	out := map[string]string{}
	for _, field := range fields {
		key := field.XMLName.Local
		switch key {
		case "Times":
			for _, v := range field.Children {
				switch v.XMLName.Local {
				case "CreationTime", "ExpiryTime", "Expires":
					out["Times/"+v.XMLName.Local] = timestamp(v.Text)
				}
			}
		case "LastTopVisibleEntry", "IsExpanded", "PreviousParentGroup":
		case "Tags":
			tags := strings.Split(field.Text, ";")
			sort.Strings(tags)
			out[key] = strings.Join(tags, ";")
		default:
			out[key] = field.value()
		}
	}
	return out
}

func (p property) value() string {
	if len(p.Children) == 0 {
		return p.Text
	}
	var parts []string
	for _, child := range p.Children {
		parts = append(parts, child.XMLName.Local+"\x00"+child.value())
	}
	if p.XMLName.Local == "CustomData" {
		sort.Strings(parts)
	}
	return strings.Join(parts, "\x00")
}

func sameVisible(a, b *tree) bool {
	return maps.EqualFunc(a.Visible, b.Visible, maps.Equal[map[string]string, map[string]string])
}

// A merge can choose the title, placement and individual values independently.
func validFields(a, b, out *tree, id string) bool {
	left, right, got := a.Visible[id], b.Visible[id], out.Visible[id]
	for k, v := range got {
		first, ok := left[k]
		second, other := right[k]
		if (!ok || first != v) && (!other || second != v) {
			return false
		}
	}
	for key := range left {
		_, both := right[key]
		if _, present := got[key]; !present && (both || right == nil) {
			return false
		}
	}
	if left == nil {
		for key := range right {
			if _, ok := got[key]; !ok {
				return false
			}
		}
	}
	return true
}

// KDBX 4 counts seconds from year one. Older exports use RFC3339.
func timestamp(value string) string {
	data, err := base64.StdEncoding.DecodeString(value)
	if err != nil || len(data) != 8 {
		return value
	}
	seconds := binary.LittleEndian.Uint64(data)
	if seconds > 315537897599 {
		return value
	}
	return time.Unix(int64(seconds)-62135596800, 0).UTC().Format(time.RFC3339)
}
