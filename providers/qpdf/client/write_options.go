package client

import (
	"regexp"
	"slices"

	"github.com/pascalandy/nicely/sdk/provider"
)

var labelSyntax = regexp.MustCompile(`^(?:[1-9][0-9]*|r[1-9][0-9]*|z):[DAaRr]?(?:/[1-9][0-9]*(?:/[^\r\n]*)?)?$`)

func needsConfirmation(call provider.Call) bool {
	for _, flag := range []string{"replace-input", "remove-acroform", "remove-info", "remove-metadata", "remove-page-labels", "remove-restrictions", "remove-structure"} {
		if call.Flags[flag] == "true" {
			return true
		}
	}
	return len(call.Lists["remove-attachment"]) > 0 || call.Flags["replace"] == "true"
}

func writeOptions(call provider.Call) ([]string, error) {
	if err := dependencies(call); err != nil {
		return nil, err
	}
	args, err := scalarOptions(call)
	if err != nil {
		return nil, err
	}
	if file := call.Flags["password-file"]; file != "" {
		path, e := regular(file)
		if e != nil {
			return nil, e
		}
		args = append(args, "--password-file="+path)
	}
	for _, row := range []struct {
		flag   string
		option string
	}{{"copy-encryption", "copy-encryption"}, {"update-from-json", "update-from-json"}} {
		if file := call.Flags[row.flag]; file != "" {
			path, e := regular(file)
			if e != nil {
				return nil, e
			}
			args = append(args, "--"+row.option+"="+path)
		}
	}
	if file := call.Flags["encryption-password-file"]; file != "" {
		value, e := passwordFile(file)
		if e != nil {
			return nil, e
		}
		args = append(args, "--encryption-file-password="+value)
	}
	if call.Flags["json-input"] == "true" {
		args = append(args, "--json-input")
	}
	if call.Flags["export-json"] == "true" {
		args = append(args, "--json-output=2")
	}
	if value := call.Flags["json-stream-data"]; value != "" {
		args = append(args, "--json-stream-data="+value)
	}
	for _, key := range call.Lists["json-key"] {
		args = append(args, "--json-key="+key)
	}
	if call.Flags["export-json"] == "true" && slices.Contains(call.Lists["json-key"], "attachments") && !slices.Contains(call.Lists["json-key"], "qpdf") {
		args = append(args, "--json-key=qpdf")
	}
	fullObjects := call.Flags["export-json"] == "true" && slices.Contains(call.Lists["json-key"], "attachments")
	if _, err := selectedObjects(call.Lists["json-object"]); err != nil {
		return nil, err
	}
	for _, obj := range call.Lists["json-object"] {
		if !fullObjects {
			args = append(args, "--json-object="+obj)
		}
	}
	for _, flag := range []string{"rotate", "remove-attachment"} {
		for _, value := range call.Lists[flag] {
			args = append(args, "--"+flag+"="+value)
		}
	}
	if len(call.Lists["label"]) > 0 {
		for _, label := range call.Lists["label"] {
			if !labelSyntax.MatchString(label) {
				return nil, inputError("qpdf.label_format")
			}
		}
		args = append(args, "--set-page-labels")
		args = append(args, call.Lists["label"]...)
		args = append(args, "--")
	}
	if value := call.Flags["split-pages"]; value != "" {
		args = append(args, "--split-pages="+value)
	}
	for _, fn := range []func(provider.Call) ([]string, error){encryption, pages, layers, attachments, copyAttachments, globalLimits} {
		more, e := fn(call)
		if e != nil {
			return nil, e
		}
		args = append(args, more...)
	}
	return args, nil
}
