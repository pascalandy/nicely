package client

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"strconv"
	"strings"

	"github.com/pascalandy/nicely/sdk/provider"
)

func passwordFile(file string) (string, error) {
	path, err := regular(file)
	if err != nil {
		return "", err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	first, _, _ := strings.Cut(string(data), "\n")
	return strings.TrimSuffix(first, "\r"), nil
}

func encryption(call provider.Call) ([]string, error) {
	if call.Flags["encrypt"] != "true" {
		return nil, nil
	}
	user, err := passwordFile(call.Flags["user-password-file"])
	if err != nil {
		return nil, err
	}
	owner, err := passwordFile(call.Flags["owner-password-file"])
	if err != nil {
		return nil, err
	}
	bits := call.Flags["bits"]
	if bits == "" {
		bits = "256"
	}
	args := []string{"--encrypt", "--user-password=" + user, "--owner-password=" + owner, "--bits=" + bits}
	for _, flag := range []string{"accessibility", "annotate", "assemble", "extract", "form", "modify-other", "modify", "print", "use-aes"} {
		if value := call.Flags[flag]; value != "" {
			args = append(args, "--"+flag+"="+value)
		}
	}
	for _, flag := range []string{"cleartext-metadata", "allow-insecure", "force-R5", "force-V4"} {
		if call.Flags[strings.ToLower(flag)] == "true" {
			args = append(args, "--"+flag)
		}
	}
	args = append(args, "--")
	if call.Flags["allow-weak-crypto"] == "true" {
		args = append(args, "--allow-weak-crypto")
	}
	return args, nil
}

type pageSource struct {
	File         string `json:"file"`
	Range        string `json:"range"`
	PasswordFile string `json:"password_file"`
}
type layer struct {
	File         string `json:"file"`
	From         string `json:"from"`
	To           string `json:"to"`
	Repeat       string `json:"repeat"`
	PasswordFile string `json:"password_file"`
}
type attachment struct {
	File        string `json:"file"`
	Key         string `json:"key"`
	Filename    string `json:"filename"`
	Description string `json:"description"`
	MimeType    string `json:"mimetype"`
	Created     string `json:"creationdate"`
	Modified    string `json:"moddate"`
}

func readList[T any](file string) ([]T, error) {
	if file == "" {
		return nil, nil
	}
	path, err := regular(file)
	if err != nil {
		return nil, err
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	d := json.NewDecoder(io.LimitReader(f, 8_000_001))
	d.DisallowUnknownFields()
	var rows []T
	if err = d.Decode(&rows); err != nil {
		return nil, inputError("qpdf.array")
	}
	var extra json.RawMessage
	if err = d.Decode(&extra); !errors.Is(err, io.EOF) {
		return nil, inputError("qpdf.array")
	}
	if len(rows) == 0 || len(rows) > 1000 {
		return nil, inputError("qpdf.array")
	}
	return rows, nil
}

func pages(call provider.Call) ([]string, error) {
	rows, err := readList[pageSource](call.Flags["pages-file"])
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	args := []string{"--pages"}
	for _, row := range rows {
		file, e := regular(row.File)
		if e != nil {
			return nil, e
		}
		args = append(args, "--file="+file)
		if row.Range != "" {
			args = append(args, "--range="+row.Range)
		}
		if row.PasswordFile != "" {
			value, e := passwordFile(row.PasswordFile)
			if e != nil {
				return nil, e
			}
			args = append(args, "--password="+value)
		}
	}
	args = append(args, "--")
	if value := call.Flags["collate"]; value != "" {
		args = append(args, "--collate="+value)
	}
	return args, nil
}

func layers(call provider.Call) ([]string, error) {
	var args []string
	for _, kind := range []string{"underlay", "overlay"} {
		rows, err := readList[layer](call.Flags[kind+"-file"])
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			file, e := regular(row.File)
			if e != nil {
				return nil, e
			}
			args = append(args, "--"+kind, "--file="+file)
			for _, pair := range [][2]string{{"from", row.From}, {"to", row.To}, {"repeat", row.Repeat}} {
				if pair[1] != "" {
					args = append(args, "--"+pair[0]+"="+pair[1])
				}
			}
			if row.PasswordFile != "" {
				value, e := passwordFile(row.PasswordFile)
				if e != nil {
					return nil, e
				}
				args = append(args, "--password="+value)
			}
			args = append(args, "--")
		}
	}
	return args, nil
}

func attachments(call provider.Call) ([]string, error) {
	rows, err := readList[attachment](call.Flags["attachments-file"])
	if err != nil {
		return nil, err
	}
	var args []string
	for _, row := range rows {
		file, e := regular(row.File)
		if e != nil {
			return nil, e
		}
		args = append(args, "--add-attachment", file)
		for _, pair := range [][2]string{{"key", row.Key}, {"filename", row.Filename}, {"description", row.Description}, {"mimetype", row.MimeType}, {"creationdate", row.Created}, {"moddate", row.Modified}} {
			if pair[1] != "" {
				args = append(args, "--"+pair[0]+"="+pair[1])
			}
		}
		if call.Flags["replace"] == "true" {
			args = append(args, "--replace")
		}
		args = append(args, "--")
	}
	return args, nil
}

type attachmentSource struct {
	File         string `json:"file"`
	PasswordFile string `json:"password_file"`
	Prefix       string `json:"prefix"`
}

func copyAttachments(call provider.Call) ([]string, error) {
	rows, err := readList[attachmentSource](call.Flags["attachment-sources-file"])
	if err != nil {
		return nil, err
	}
	for _, file := range call.Lists["copy-attachments-from"] {
		rows = append(rows, attachmentSource{File: file, Prefix: call.Flags["prefix"]})
	}
	var args []string
	for _, row := range rows {
		file, err := regular(row.File)
		if err != nil {
			return nil, err
		}
		args = append(args, "--copy-attachments-from", file)
		if row.PasswordFile != "" {
			value, err := passwordFile(row.PasswordFile)
			if err != nil {
				return nil, err
			}
			args = append(args, "--password="+value)
		}
		if row.Prefix != "" {
			args = append(args, "--prefix="+row.Prefix)
		}
		args = append(args, "--")
	}
	return args, nil
}

func globalLimits(call provider.Call) ([]string, error) {
	args := []string{"--global"}
	if call.Flags["no-default-limits"] == "true" {
		args = append(args, "--no-default-limits")
	}
	for _, flag := range []string{"parser-max-container-size", "parser-max-container-size-damaged", "parser-max-errors", "parser-max-nesting", "max-stream-filters"} {
		if value := call.Flags[flag]; value != "" {
			if _, err := strconv.ParseUint(value, 10, 64); err != nil {
				return nil, inputError("qpdf.limit_format")
			}
			args = append(args, "--"+flag+"="+value)
		}
	}
	if len(args) == 1 {
		return nil, nil
	}
	return append(args, "--"), nil
}
