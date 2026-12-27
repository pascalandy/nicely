package client

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"strings"

	"github.com/pascalandy/nicely/sdk/platform"
)

type PresetEntry struct {
	Category    string `json:"category"`
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
}

type PresetListReq struct {
	ImportFiles []string
	ImportGUI   bool
	Verbose     *int
}

type PresetListResult struct {
	Presets []PresetEntry `json:"presets"`
}

type PresetExportReq struct {
	Name        string
	Description string
	Opts        EncodeOpts
}

type PresetDocument struct {
	VersionMajor int              `json:"VersionMajor"`
	VersionMinor int              `json:"VersionMinor"`
	VersionMicro int              `json:"VersionMicro"`
	PresetList   []map[string]any `json:"PresetList"`
}

type PresetExportResult struct {
	Preset PresetDocument `json:"preset"`
}

type PresetWriteReq struct {
	Name           string
	Description    string
	Output         string
	Opts           EncodeOpts
	AllowOverwrite bool
}

type PresetWriteResult struct {
	Output string `json:"output"`
	Bytes  int64  `json:"bytes"`
}

func (c *Client) ListPresets(ctx context.Context, req PresetListReq) (PresetListResult, error) {
	args := []string{}
	for _, file := range req.ImportFiles {
		if err := ValidateRegularFile(file, "preset-import-file"); err != nil {
			return PresetListResult{}, err
		}
		args = append(args, "--preset-import-file", file)
	}
	if req.ImportGUI {
		args = append(args, "--preset-import-gui")
	}
	if err := ValidateVerbose(req.Verbose); err != nil {
		return PresetListResult{}, err
	}
	if req.Verbose != nil {
		args = append(args, fmt.Sprintf("--verbose=%d", *req.Verbose))
	}
	args = append(args, "--preset-list")
	raw, err := c.invoke(ctx, "", modeRead, keepStdout, args...)
	if err != nil {
		return PresetListResult{}, err
	}
	presets, err := parsePresetList(raw.stderr)
	if err != nil {
		return PresetListResult{}, err
	}
	return PresetListResult{Presets: presets}, nil
}

func (c *Client) ExportPreset(ctx context.Context, req PresetExportReq) (PresetExportResult, error) {
	if err := ValidatePresetName(req.Name); err != nil {
		return PresetExportResult{}, err
	}
	args, err := BuildEncodeArgs(req.Opts)
	if err != nil {
		return PresetExportResult{}, err
	}
	args = append(args, "--preset-export", req.Name)
	if req.Description != "" {
		args = append(args, "--preset-export-description", req.Description)
	}
	raw, err := c.invoke(ctx, "", modeRead, keepStdout, args...)
	if err != nil {
		return PresetExportResult{}, err
	}
	doc, err := parsePresetDocument(raw.stdout)
	if err != nil {
		return PresetExportResult{}, err
	}
	return PresetExportResult{Preset: doc}, nil
}

func (c *Client) WritePreset(ctx context.Context, req PresetWriteReq) (PresetWriteResult, error) {
	if err := ValidatePresetName(req.Name); err != nil {
		return PresetWriteResult{}, err
	}
	args, err := BuildEncodeArgs(req.Opts)
	if err != nil {
		return PresetWriteResult{}, err
	}
	resolved, _, err := resolveOutputTarget(req.Output, "output")
	if err != nil {
		return PresetWriteResult{}, err
	}
	out := platform.FileOutput{Path: resolved, Replace: req.AllowOverwrite}
	size, err := out.PublishContext(ctx, func(path string) error {
		args = append(args, "--preset-export", req.Name, "--preset-export-file", path)
		if req.Description != "" {
			args = append(args, "--preset-export-description", req.Description)
		}
		_, err := c.invoke(ctx, req.Output, modeRead, discardStdout, args...)
		return err
	}, func(r io.Reader) error {
		data, err := io.ReadAll(r)
		if err != nil {
			return err
		}
		doc, err := parsePresetDocument(data)
		if err != nil {
			return err
		}
		if doc.PresetList[0]["PresetName"] != req.Name {
			return malformed("exported preset name")
		}
		return nil
	})
	if err != nil {
		if !req.AllowOverwrite && errors.Is(err, fs.ErrExist) {
			return PresetWriteResult{}, &ConfirmationRequiredError{Path: req.Output, Reason: "destination exists"}
		}
		if errors.Is(err, platform.ErrOutputChanged) {
			return PresetWriteResult{}, err
		}
		var problem interface{ Code() string }
		if errors.As(err, &problem) {
			return PresetWriteResult{}, err
		}
		return PresetWriteResult{}, &RuntimeError{Reason: "could not save handbrake preset"}
	}
	return PresetWriteResult{Output: req.Output, Bytes: size}, nil
}

func parsePresetDocument(raw []byte) (PresetDocument, error) {
	var parsed struct {
		VersionMajor *int             `json:"VersionMajor"`
		VersionMinor *int             `json:"VersionMinor"`
		VersionMicro *int             `json:"VersionMicro"`
		PresetList   []map[string]any `json:"PresetList"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return PresetDocument{}, malformed("exported preset JSON")
	}
	if parsed.VersionMajor == nil || *parsed.VersionMajor <= 0 ||
		parsed.VersionMinor == nil || *parsed.VersionMinor < 0 ||
		parsed.VersionMicro == nil || *parsed.VersionMicro < 0 ||
		len(parsed.PresetList) == 0 {
		return PresetDocument{}, malformed("exported preset JSON")
	}
	for _, entry := range parsed.PresetList {
		name, ok := entry["PresetName"].(string)
		if !ok || strings.TrimSpace(name) == "" {
			return PresetDocument{}, malformed("exported preset entry")
		}
	}
	return PresetDocument{
		VersionMajor: *parsed.VersionMajor,
		VersionMinor: *parsed.VersionMinor,
		VersionMicro: *parsed.VersionMicro,
		PresetList:   parsed.PresetList,
	}, nil
}

func parsePresetList(stderr []byte) ([]PresetEntry, error) {
	text := strings.ReplaceAll(string(stderr), "\r\n", "\n")
	lines := strings.Split(text, "\n")
	var (
		entries           []PresetEntry
		category          string
		inCategory        bool
		seenCategory      bool
		seenCategoryEntry bool
		seenExit          bool
	)
	for _, raw := range lines {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			continue
		}
		if trimmed == "HandBrake has exited." {
			seenExit = true
			continue
		}
		if _, noise := strings.CutPrefix(trimmed, "["); noise {
			continue
		}
		if _, noise := strings.CutPrefix(trimmed, "Cannot load "); noise {
			continue
		}
		if _, noise := strings.CutPrefix(trimmed, "HandBrake "); noise {
			continue
		}
		if _, noise := strings.CutSuffix(trimmed, "CPUs detected"); noise {
			continue
		}
		indent := leadingSpaces(raw)
		switch {
		case indent == 0:
			if cat, isCat := strings.CutSuffix(trimmed, "/"); isCat && cat != "" {
				category, inCategory, seenCategory = cat, true, true
			} else if seenCategory && seenCategoryEntry {
				// Top-level custom presets follow built-in categories in HandBrakeCLI output.
				category, inCategory = "", false
				entries = append(entries, PresetEntry{Category: "", Name: trimmed})
			} else {
				return nil, malformed("preset list")
			}
		case indent == 4:
			if inCategory {
				seenCategoryEntry = true
				entries = append(entries, PresetEntry{Category: category, Name: trimmed})
			} else if len(entries) > 0 {
				appendDescription(&entries[len(entries)-1], trimmed)
			} else {
				return nil, malformed("preset list")
			}
		case indent >= 8 && len(entries) > 0:
			appendDescription(&entries[len(entries)-1], trimmed)
		default:
			return nil, malformed("preset list")
		}
	}
	if !seenCategory || !seenCategoryEntry || !seenExit || len(entries) == 0 {
		return nil, malformed("preset list")
	}
	return entries, nil
}

func appendDescription(entry *PresetEntry, line string) {
	if entry.Description == "" {
		entry.Description = line
		return
	}
	entry.Description += " " + line
}

func leadingSpaces(s string) int {
	n := 0
	for n < len(s) && s[n] == ' ' {
		n++
	}
	return n
}
