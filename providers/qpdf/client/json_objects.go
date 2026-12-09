package client

import (
	"encoding/json"
	"errors"
	"strings"
)

func selectedObjects(filters []string) (map[string]bool, error) {
	keys := map[string]bool{}
	for _, value := range filters {
		if value == "trailer" {
			keys[value] = true
			continue
		}
		parts := strings.Split(value, ",")
		if len(parts) > 2 {
			return nil, errors.New("json-object: trailer|object[,generation]")
		}
		if len(parts) == 1 {
			parts = append(parts, "0")
		}
		for i, part := range parts {
			if part == "" {
				return nil, errors.New("json-object: trailer|object[,generation]")
			}
			for _, digit := range part {
				if digit < '0' || digit > '9' {
					return nil, errors.New("json-object: trailer|object[,generation]")
				}
			}
			parts[i] = strings.TrimLeft(part, "0")
			if parts[i] == "" {
				parts[i] = "0"
			}
		}
		keys["obj:"+parts[0]+" "+parts[1]+" R"] = true
	}
	return keys, nil
}

func filterObjects(document map[string]json.RawMessage, filters []string) error {
	keys, err := selectedObjects(filters)
	if err != nil {
		return err
	}
	var tables []json.RawMessage
	if json.Unmarshal(document["qpdf"], &tables) != nil || len(tables) != 2 {
		return errors.New("qpdf object table")
	}
	var objects map[string]json.RawMessage
	if err := json.Unmarshal(tables[1], &objects); err != nil {
		return err
	}
	for key := range objects {
		if !keys[key] {
			delete(objects, key)
		}
	}
	tables[1], err = json.Marshal(objects)
	if err != nil {
		return err
	}
	document["qpdf"], err = json.Marshal(tables)
	return err
}
