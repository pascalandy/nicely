package client

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"

	"github.com/pascalandy/nicely/sdk/provider"
)

// Inspection is what clamscan finds out about one file and the files inside it.
type Inspection struct {
	Report
	Bytes    int64
	SHA256   string
	FileType string
	Contents int
	Metadata map[string]any
}

// Inspect scans one file for all matches, and reads the metadata that clamscan writes about it.
func (c Client) Inspect(ctx context.Context, call provider.Call, path string, o Options) (Inspection, error) {
	args, err := c.prepare(ctx, call, o)
	if err != nil {
		return Inspection{}, err
	}
	if err := checkFile("input", path); err != nil {
		return Inspection{}, err
	}
	if info, err := os.Stat(path); err == nil && info.Size() == 0 {
		return Inspection{}, &UsageError{Field: "input", Detail: "the file is empty: " + provider.Display(path)}
	}
	work, remove, err := workspace()
	if err != nil {
		return Inspection{}, err
	}
	defer remove()
	report, err := c.single(ctx, call, o, work, path, append(args, "--allmatch", "--gen-json", "--leave-temps"))
	if err != nil {
		return Inspection{}, err
	}
	result, err := readMetadata(filepath.Join(work, "temp"), path)
	if err != nil {
		return Inspection{}, &RuntimeError{Err: err}
	}
	result.Report = report
	return result, nil
}

// single scans one file, whose failure is the failure of the call.
func (c Client) single(ctx context.Context, call provider.Call, o Options, work, path string, args []string) (Report, error) {
	report, err := c.run(ctx, call, o, work, []File{{Path: path}}, args)
	if err == nil {
		err = report.Files[0].Err
	}
	return report, err
}

func readMetadata(temp, path string) (Inspection, error) {
	// clamscan names the folder of the file after its link.
	entries, err := os.ReadDir(temp)
	if err != nil {
		return Inspection{}, err
	}
	if entries = slices.DeleteFunc(entries, func(e os.DirEntry) bool { return !e.IsDir() }); len(entries) != 1 {
		return Inspection{}, fmt.Errorf("%d metadata folders", len(entries))
	}
	file, err := os.Open(filepath.Join(temp, entries[0].Name(), "metadata.json"))
	if err != nil {
		return Inspection{}, err
	}
	defer func() { _ = file.Close() }()
	data, err := io.ReadAll(io.LimitReader(file, metadataCap+1))
	if err != nil {
		return Inspection{}, err
	}
	if len(data) > metadataCap {
		return Inspection{}, fmt.Errorf("metadata over %d bytes", metadataCap)
	}
	var fields struct {
		FileSize *int64
		FileType string
		SHA256   string `json:"sha2-256"`
	}
	if err := json.Unmarshal(data, &fields); err != nil {
		return Inspection{}, err
	}
	if fields.FileSize == nil || fields.FileType == "" || len(fields.SHA256) != 64 {
		return Inspection{}, fmt.Errorf("metadata without a size, a type, or a hash")
	}
	result := Inspection{Bytes: *fields.FileSize, FileType: fields.FileType, SHA256: fields.SHA256}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	if err := decoder.Decode(&result.Metadata); err != nil {
		return Inspection{}, err
	}
	result.Contents = clean(result.Metadata)
	result.Metadata["FileName"] = filepath.Base(path)
	return result, nil
}

// clean drops each FilePath, which names a temporary file, and counts the contained files.
func clean(object map[string]any) int {
	delete(object, "FilePath")
	count := 0
	contained, _ := object["ContainedObjects"].([]any)
	for _, item := range contained {
		if child, ok := item.(map[string]any); ok {
			count += 1 + clean(child)
		}
	}
	return count
}
