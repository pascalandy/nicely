package client

import (
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

func (r Request) workbook(ctx context.Context, call provider.Call) (string, *contract.Outcome) {
	dir, err := os.MkdirTemp("", "csvkit-")
	if err != nil {
		return "", Runtime(call)
	}
	defer func() { _ = os.RemoveAll(dir) }()
	input := r.Values["input"]
	ext := strings.ToLower(filepath.Ext(input))
	if ext != ".xlsx" && ext != ".xls" {
		return "", invalid(call)
	}
	r.Values["input"] = filepath.Join(dir, "book"+ext)
	src, err := os.Open(input)
	if err != nil {
		return "", invalid(call)
	}
	defer func() { _ = src.Close() }()
	dst, err := os.Create(r.Values["input"])
	if err != nil {
		return "", Runtime(call)
	}
	_, err = io.Copy(dst, src)
	if closeErr := dst.Close(); err != nil || closeErr != nil {
		return "", Runtime(call)
	}
	names := r
	names.Op.Options = []string{"--names"}
	raw, problem := names.execute(ctx, call)
	if problem != nil {
		return "", problem
	}
	labels := strings.Split(strings.TrimSuffix(string(raw), "\n"), "\n")
	if _, problem := r.execute(ctx, call); problem != nil {
		return "", problem
	}
	sheets := []Sheet{}
	for i, label := range labels {
		file := filepath.Join(dir, "book_"+strconv.Itoa(i)+".csv")
		b, err := os.ReadFile(file)
		if err != nil || !utf8.Valid(b) || label == "" {
			return "", Runtime(call)
		}
		sheets = append(sheets, Sheet{i, label, string(b)})
	}
	b, err := json.Marshal(sheets)
	if err != nil {
		return "", Runtime(call)
	}
	if len(b) > limit && r.Values["output"] == "" {
		return "", failure(call, CodeLimit)
	}
	return string(b), nil
}

type Sheet struct {
	Index int    `json:"index"`
	Name  string `json:"name"`
	CSV   string `json:"csv"`
}
