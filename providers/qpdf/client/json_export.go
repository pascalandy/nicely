package client

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"

	"github.com/pascalandy/nicely/sdk/provider"
)

func finishJSONExport(call provider.Call, file, output string) error {
	body, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	var document map[string]json.RawMessage
	if json.Unmarshal(body, &document) != nil || document == nil {
		return errors.New("qpdf JSON document")
	}
	_, attachments := document["attachments"]
	if attachments {
		if err := attachmentDates(document); err != nil {
			return err
		}
		if len(call.Lists["json-object"]) > 0 && slices.Contains(call.Lists["json-key"], "qpdf") {
			if err := filterObjects(document, call.Lists["json-object"]); err != nil {
				return err
			}
		}
	}
	external := call.Flags["json-stream-data"] == "file"
	if external {
		if err := relocateStreams(document, filepath.Dir(file), output); err != nil {
			return err
		}
	}
	if attachments && len(call.Lists["json-key"]) > 0 && !slices.Contains(call.Lists["json-key"], "qpdf") {
		delete(document, "qpdf")
	}
	if !attachments && !external {
		return nil
	}
	fixed, err := json.Marshal(document)
	if err != nil {
		return err
	}
	return os.WriteFile(file, fixed, 0o600)
}

// relocateStreams binds external data files to their published directory.
func relocateStreams(document map[string]json.RawMessage, stage, output string) error {
	raw, exists := document["qpdf"]
	if !exists {
		return nil
	}
	var tables []json.RawMessage
	if json.Unmarshal(raw, &tables) != nil || len(tables) != 2 {
		return errors.New("qpdf object table")
	}
	var objects map[string]map[string]json.RawMessage
	if err := json.Unmarshal(tables[1], &objects); err != nil {
		return err
	}
	for _, object := range objects {
		raw, exists := object["stream"]
		if !exists {
			continue
		}
		var stream map[string]json.RawMessage
		if json.Unmarshal(raw, &stream) != nil || stream == nil {
			return errors.New("qpdf stream fields")
		}
		raw, exists = stream["datafile"]
		if !exists {
			continue
		}
		var path string
		if err := json.Unmarshal(raw, &path); err != nil {
			return err
		}
		relative, err := filepath.Rel(stage, path)
		if err != nil || !filepath.IsLocal(relative) {
			return errors.New("qpdf stream path")
		}
		if _, err := regular(path); err != nil {
			return err
		}
		stream["datafile"], err = json.Marshal(filepath.Join(output, relative))
		if err != nil {
			return err
		}
		object["stream"], err = json.Marshal(stream)
		if err != nil {
			return err
		}
	}
	var err error
	tables[1], err = json.Marshal(objects)
	if err != nil {
		return err
	}
	document["qpdf"], err = json.Marshal(tables)
	return err
}
