package client

import (
	"bytes"
	"encoding/json"
	"regexp"
	"strconv"

	"github.com/pascalandy/nicely/sdk/platform"
)

var stats = regexp.MustCompile(`^Indexed ([0-9]+) notes? in [^\n]+\n\s*\+ ([0-9]+) added\n\s*~ ([0-9]+) modified\n\s*- ([0-9]+) removed\s*$`)

func validRows(rows []fields, key string) bool {
	if rows == nil {
		return false
	}
	for _, row := range rows {
		if s, ok := row[key].(string); !ok || s == "" {
			return false
		}
	}
	return true
}

func (r Request) decode(data []byte) fields {
	switch r.Command {
	case "init":
		if platform.CheckRegularInput(r.Notebook+"/.zk/config.toml") == nil {
			return fields{"initialized": true}
		}
	case "index":
		m := stats.FindSubmatch(data)
		if len(m) != 5 {
			return nil
		}
		out := fields{}
		for i, k := range []string{"indexed", "added", "modified", "removed"} {
			v, err := strconv.Atoi(string(m[i+1]))
			if err != nil {
				return nil
			}
			out[k] = v
		}
		return out
	case "config":
		var obj fields
		if json.Unmarshal(data, &obj) == nil && obj != nil {
			return fields{"objects": obj, "count": len(obj)}
		}
	case "graph":
		var graph struct{ Notes, Links []fields }
		if json.Unmarshal(data, &graph) == nil && validRows(graph.Notes, "path") && validRows(graph.Links, "sourcePath") {
			return fields{"notes": graph.Notes, "links": graph.Links, "count": len(graph.Notes), "link_count": len(graph.Links)}
		}
	case "tags", "list":
		var rows []fields
		if len(bytes.TrimSpace(data)) == 0 {
			data = []byte("[]")
		}
		if json.Unmarshal(data, &rows) != nil {
			return nil
		}
		if r.Command == "list" && validRows(rows, "path") {
			return fields{"notes": rows, "count": len(rows)}
		}
		if r.Command == "tags" && validRows(rows, "name") {
			for _, row := range rows {
				if _, ok := row["noteCount"].(float64); !ok {
					return nil
				}
			}
			return fields{"tags": rows, "count": len(rows)}
		}
	}
	return nil
}
