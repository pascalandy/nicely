package client

import (
	"context"
	"encoding/json"
	"strconv"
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
	args = flag(args, "test-json-schema", req.TestJSONSchema)
	raw, warnings, err := c.invoke(ctx, req.Common, req.Input, modeJSON, largeOutput, append([]string{fileArg(req.Input)}, args...)...)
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
	if value, ok := data["encrypt"]; ok {
		var encryption map[string]json.RawMessage
		if err := json.Unmarshal(value, &encryption); err != nil {
			return JSONExportResult{}, malformed("JSON encryption parameters")
		}
		if recovered := encryption["recovereduserpassword"]; recovered != nil && string(recovered) != "null" {
			encryption["recovereduserpassword"] = json.RawMessage("null")
			data["encrypt"], err = json.Marshal(encryption)
			if err != nil {
				return JSONExportResult{}, malformed("JSON encryption parameters")
			}
		}
	}
	return JSONExportResult{Version: version, Data: data, Warnings: warnings}, nil
}

func (c *Client) JSONWrite(ctx context.Context, req JSONWriteReq) (WriteResult, error) {
	args, err := jsonArgs("json-output", req.Version, req.Keys, req.Objects, req.StreamData, req.DecodeLevel, true)
	if err != nil {
		return WriteResult{}, err
	}
	if req.StreamPrefix != "" && req.StreamData != "file" {
		return WriteResult{}, &UsageError{Name: "json-stream-prefix", Reason: "a stream prefix requires json-stream-data=file"}
	}
	args = valueArg(args, "json-stream-prefix", fileArg(req.StreamPrefix))
	write := SimpleWriteReq{Input: req.Input, Output: req.Output, Common: req.Common}
	if req.StreamData == "file" {
		return c.writeWithSidecars(ctx, write, modeJSON, args)
	}
	return c.writeJSON(ctx, write, args...)
}

func (c *Client) JSONCreate(ctx context.Context, req JSONCreateReq) (WriteResult, error) {
	return c.writeJSON(ctx, SimpleWriteReq(req), "--json-input")
}

func (c *Client) JSONUpdate(ctx context.Context, req JSONUpdateReq) (WriteResult, error) {
	if req.JSON == "" {
		return WriteResult{}, missing("json")
	}
	return c.writeJSON(ctx, SimpleWriteReq{Input: req.Input, Output: req.Output, Common: req.Common}, "--update-from-json="+fileArg(req.JSON))
}

func (c *Client) writeJSON(ctx context.Context, req SimpleWriteReq, flags ...string) (WriteResult, error) {
	return c.writePDF(ctx, req, modeJSON, false, false, flags)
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
