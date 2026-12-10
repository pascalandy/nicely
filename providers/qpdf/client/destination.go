package client

import (
	"os"
	"path/filepath"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

func prepareOutput(call provider.Call, raw string, directory bool) (string, *Failure) {
	invalid := func() (string, *Failure) {
		return "", &Failure{contract.UsageInvalid, call.Printer.T("qpdf.output")}
	}
	if raw == "" || raw == "-" {
		return invalid()
	}
	path, err := filepath.Abs(raw)
	if err != nil {
		return "", &Failure{contract.UsageInvalid, err.Error()}
	}
	parent, err := os.Stat(filepath.Dir(path))
	if err != nil || !parent.IsDir() {
		return invalid()
	}
	info, err := os.Lstat(path)
	if err != nil && !os.IsNotExist(err) {
		return "", &Failure{contract.Runtime, err.Error()}
	}
	if err == nil {
		if !directory && !info.Mode().IsRegular() {
			return invalid()
		}
		if directory {
			return "", &Failure{contract.UsageInvalid, call.Printer.T("qpdf.new_directory")}
		}
		if call.Flags["force"] != "true" {
			return "", &Failure{contract.ConfirmationRequired, call.Printer.T("qpdf.confirm")}
		}
	}
	return path, nil
}
