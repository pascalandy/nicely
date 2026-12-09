package qpdf

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"

	"github.com/pascalandy/nicely/providers/qpdf/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

// on reports whether the caller set the switch name.
func on(call provider.Call, name string) bool { return call.Flags[name] == "true" }

// input returns the PDF of the first argument, with --password-file.
func input(call provider.Call) client.Input {
	return client.Input{Path: call.Args[0], PasswordFile: call.Flags["password-file"]}
}

// limits returns the parse options that qpdf check and qpdf rewrite share.
func limits(call provider.Call) client.Limits {
	return client.Limits{
		NoRecovery:          on(call, "no-recovery"),
		IgnoreXrefStreams:   on(call, "ignore-xref-streams"),
		MaxNesting:          call.Flags["max-nesting"],
		MaxContainer:        call.Flags["max-container"],
		MaxContainerDamaged: call.Flags["max-container-damaged"],
		MaxErrors:           call.Flags["max-errors"],
		MaxFilters:          call.Flags["max-filters"],
		NoDefaultLimits:     on(call, "no-default-limits"),
	}
}

// usage returns a USAGE_INVALID outcome with the message and hint of id.
func usage(call provider.Call, id string, data map[string]any) *contract.Outcome {
	return &contract.Outcome{Errors: []contract.Problem{{Code: contract.UsageInvalid, Message: call.Printer.T(id, data), Hint: call.Printer.T(id+"_hint", data)}}}
}

// existing checks that each path names a file that exists, before qpdf
// runs, so a missing file fails as a usage error with its path.
func existing(call provider.Call, paths ...string) *contract.Outcome {
	for _, path := range paths {
		if path == "" {
			continue
		}
		info, err := os.Stat(path)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			return usage(call, "qpdf.input.missing", map[string]any{"Path": path})
		case err != nil:
			return usage(call, "qpdf.input.unreadable", map[string]any{"Path": path, "Detail": err.Error()})
		case info.IsDir():
			return usage(call, "qpdf.input.folder", map[string]any{"Path": path})
		}
	}
	return nil
}

// versionPattern is the format major.minor[.extension-level] of
// --min-version, which --force-version takes too.
var versionPattern = regexp.MustCompile(`^[0-9]+\.[0-9]+(\.[0-9]+)?$`)

// version checks a PDF version before qpdf runs. qpdf writes any text of
// --force-version into the header, as the experiment with x shows.
func version(call provider.Call, names ...string) *contract.Outcome {
	for _, name := range names {
		v, given := call.Flags[name]
		if given && !versionPattern.MatchString(v) {
			return usage(call, "qpdf.version.invalid", map[string]any{"Flag": "--" + name, "Value": v})
		}
	}
	return nil
}

// absolute returns path as an absolute path, so each answer names it whole.
func absolute(path string) string {
	abs, err := filepath.Abs(path)
	if err != nil {
		return path
	}
	return abs
}
