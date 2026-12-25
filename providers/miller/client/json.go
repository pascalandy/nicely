package client

import (
	"bufio"
	"encoding/json"
	"io"
	"os"
)

// checkKeys refuses a JSON file where one map holds a key twice, because Miller keeps only the last value.
// Miller also refuses damaged JSON, and names the fault, so this reader ignores it.
func checkKeys(path, compression string) error {
	f, err := os.Open(path)
	if err != nil {
		return drift(err.Error())
	}
	defer func() { _ = f.Close() }()
	r := io.Reader(bufio.NewReader(f))
	if open := opener(path, compression); open != nil {
		if r, err = open(r); err != nil {
			return drift(err.Error())
		}
	}
	if key := repeatedKey(r); key != "" {
		return &Error{Code: CodeInvalidInput, Path: path, Detail: "one map holds the key " + key + " twice"}
	}
	return nil
}

func repeatedKey(r io.Reader) string {
	dec := json.NewDecoder(r)
	dec.UseNumber()
	// Each open map has its keys, and each open list has nil. In a map, a key and a value take turns.
	var open []map[string]bool
	key := false
	for {
		token, err := dec.Token()
		if err != nil {
			return ""
		}
		switch t := token.(type) {
		case json.Delim:
			switch t {
			case '{':
				open, key = append(open, map[string]bool{}), true
				continue
			case '[':
				open, key = append(open, nil), false
				continue
			}
			open = open[:len(open)-1]
		case string:
			if key {
				keys := open[len(open)-1]
				if keys[t] {
					return t
				}
				keys[t], key = true, false
				continue
			}
		}
		key = len(open) > 0 && open[len(open)-1] != nil
	}
}
