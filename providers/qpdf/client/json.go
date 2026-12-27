package client

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strconv"

	"github.com/pascalandy/nicely/sdk/platform"
)

type JSONExportReq struct {
	Input          string
	Version        int
	Keys           []string
	Objects        []string
	StreamData     string
	DecodeLevel    string
	TestJSONSchema bool
	Common         CommonOpts
}

type JSONExportResult struct {
	Version  int
	Data     map[string]json.RawMessage
	Warnings []string
}

type JSONWriteReq struct {
	NoOverwrite  bool
	Input        string
	Output       string
	Version      int
	Keys         []string
	Objects      []string
	StreamData   string
	StreamPrefix string
	DecodeLevel  string
	Common       CommonOpts
}

type JSONCreateReq struct {
	Input  string
	Output string
	Common CommonOpts
}

type JSONUpdateReq struct {
	Input  string
	JSON   string
	Output string
	Common CommonOpts
}

func (c *Client) JSONExport(ctx context.Context, req JSONExportReq) (JSONExportResult, error) {
	if req.Input == "" {
		return JSONExportResult{}, missing("input")
	}
	args, err := jsonArgs("json", req.Version, req.Keys, req.Objects, req.StreamData, req.DecodeLevel, false)
	if err != nil {
		return JSONExportResult{}, err
	}
	rules := exitRules{}
	if req.TestJSONSchema {
		args = flag(args, "test-json-schema", true)
		rules.mode = modeJSONSchema
	}
	raw, warnings, err := c.invoke(ctx, req.Common, req.Input, rules, largeOutput, append([]string{fileArg(req.Input)}, args...)...)
	if err != nil {
		return JSONExportResult{}, err
	}
	var data map[string]json.RawMessage
	if err := json.Unmarshal(raw.stdout, &data); err != nil {
		return JSONExportResult{}, malformed("JSON output")
	}
	var version int
	if err := json.Unmarshal(data["version"], &version); err != nil || version < 1 {
		return JSONExportResult{}, malformed("JSON version")
	}
	if _, err := scrubEncryptedJSON(data); err != nil {
		return JSONExportResult{}, err
	}
	return JSONExportResult{Version: version, Data: data, Warnings: warnings}, nil
}

func scrubEncryptedJSON(data map[string]json.RawMessage) (bool, error) {
	value, ok := data["encrypt"]
	if !ok {
		return false, nil
	}
	var encryption map[string]json.RawMessage
	if err := json.Unmarshal(value, &encryption); err != nil {
		return false, malformed("JSON encryption parameters")
	}
	if recovered := encryption["recovereduserpassword"]; recovered == nil || string(recovered) == "null" {
		return false, nil
	}
	encryption["recovereduserpassword"] = json.RawMessage("null")
	scrubbed, err := json.Marshal(encryption)
	if err != nil {
		return false, malformed("JSON encryption parameters")
	}
	data["encrypt"] = scrubbed
	return true, nil
}

func scrubJSONFile(path string) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return &RuntimeError{Reason: "could not read staged qpdf output"}
	}
	var data map[string]json.RawMessage
	if err := json.Unmarshal(raw, &data); err != nil || data == nil {
		return malformed("JSON output")
	}
	changed, err := scrubEncryptedJSON(data)
	if err != nil || !changed {
		return err
	}
	raw, err = json.MarshalIndent(data, "", "  ")
	if err != nil {
		return malformed("JSON output")
	}
	if err := os.WriteFile(path, append(raw, '\n'), 0o600); err != nil {
		return &RuntimeError{Reason: "could not write qpdf output"}
	}
	return nil
}

func (c *Client) JSONWrite(ctx context.Context, req JSONWriteReq) (WriteResult, error) {
	args, err := jsonArgs("json-output", req.Version, req.Keys, req.Objects, req.StreamData, req.DecodeLevel, true)
	if err != nil {
		return WriteResult{}, err
	}
	if req.StreamPrefix != "" && req.StreamData != "file" {
		return WriteResult{}, &UsageError{Name: "json-stream-prefix", Reason: "a stream prefix requires json-stream-data=file"}
	}
	var streams *generatedSet
	if req.StreamData == "file" {
		prefix := req.StreamPrefix
		if prefix == "" {
			prefix = req.Output
		}
		streams, err = newGeneratedSet(req.Input, prefix, req.NoOverwrite)
		if err != nil {
			return WriteResult{}, err
		}
		defer platform.CleanupStage(ctx, streams.dir)
		args = valueArg(args, "json-stream-prefix", filepath.Join(streams.dir, "stream"))
	}
	write := SimpleWriteReq{Input: req.Input, Output: req.Output, Common: req.Common}
	// qpdf 12.4.2 emits only the qpdf key by default in JSON output files.
	return c.writePDF(ctx, write, writeOptions{streams: streams, scrubJSON: slices.Contains(req.Keys, "encrypt")}, args)
}

func (c *Client) JSONCreate(ctx context.Context, req JSONCreateReq) (WriteResult, error) {
	opts := writeOptions{jsonInputArg: fileArg(req.Input)}
	return c.writePDF(ctx, SimpleWriteReq(req), opts, []string{"--json-input"})
}

func (c *Client) JSONUpdate(ctx context.Context, req JSONUpdateReq) (WriteResult, error) {
	if req.JSON == "" {
		return WriteResult{}, missing("json")
	}
	jsonArg := fileArg(req.JSON)
	write := SimpleWriteReq{Input: req.Input, Output: req.Output, Common: req.Common}
	return c.writePDF(ctx, write, writeOptions{jsonInputArg: jsonArg}, []string{"--update-from-json=" + jsonArg})
}

func jsonArgs(name string, version int, keys, objects []string, streamData, decodeLevel string, allowFile bool) ([]string, error) {
	args := []string{"--" + name}
	if version != 0 {
		if version < 0 {
			return nil, nonNegativeError("json-version")
		}
		args[0] += "=" + strconv.Itoa(version)
	}
	if streamData != "" {
		if err := ValidateJSONStreamData(streamData, allowFile); err != nil {
			return nil, err
		}
	}
	if decodeLevel != "" {
		if err := ValidateDecodeLevel(decodeLevel); err != nil {
			return nil, err
		}
		args = valueArg(args, "decode-level", decodeLevel)
	}
	for _, key := range keys {
		if key == "" {
			return nil, missing("json-key")
		}
		args = append(args, "--json-key="+key)
	}
	for _, object := range objects {
		if object == "" {
			return nil, missing("json-object")
		}
		args = append(args, "--json-object="+object)
	}
	return valueArg(args, "json-stream-data", streamData), nil
}
