package live

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"math"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/pascalandy/nicely/sdk/contract"
)

var prefix = regexp.MustCompile("^([0-9a-f]{2}){1,32}$")

// The envelope keys hold no result of the command.
var envelope = []string{"ok", "contract_version", "errors", "warnings"}

// checkAssertion needs no manifest. The harness checks the command against the pinned manifest.
// A success names a specific field or file. A refusal names one error code.
func checkAssertion(a Assertion, fixtures map[string][]byte) error {
	if n := len(a.Args); n < 2 || a.Args[n-1] != "--json" {
		return fmt.Errorf("name a command and end its arguments with --json")
	}
	for _, arg := range a.Args {
		if !localArg(arg) {
			return fmt.Errorf("each argument must stay inside the assertion folder")
		}
	}
	e := a.Expected
	isStdoutReport := e.Exit == int(contract.ExitHuman) && e.Code == ""
	switch {
	case e.Exit < 0 || e.Exit > 255:
		return fmt.Errorf("expected an exit from 0 to 255")
	case e.Exit == 0 && (e.Code != "" || len(e.Fields)+len(e.Files)+len(a.Equal) == 0):
		return fmt.Errorf("a success needs an expected field, equal check, or file and no error code")
	case isStdoutReport && len(e.Fields)+len(e.Files)+len(a.Equal) == 0:
		return fmt.Errorf("a report outcome needs an expected field, equal check, or file")
	case e.Exit != 0 && !isStdoutReport && (e.Code == "" || len(e.Fields) != 0 || len(a.Equal) != 0):
		return fmt.Errorf("a refusal needs one error code and no field or equal check")
	}
	for name, value := range e.Fields {
		number, isNumber := value.(float64)
		_, isBool := value.(bool)
		if slices.Contains(envelope, name) || !isBool && (!isNumber || math.IsInf(number, 0) || math.IsNaN(number)) {
			return fmt.Errorf("%s: expected a numeric or boolean result field", name)
		}
	}
	for name, raw := range a.Equal {
		if name == "" || slices.Contains(envelope, name) {
			return fmt.Errorf("%q: invalid equal key", name)
		}
		if _, overlap := e.Fields[name]; overlap {
			return fmt.Errorf("%s: equal key overlaps expected fields", name)
		}
		if _, err := parseSingleJSON(raw); err != nil {
			return fmt.Errorf("%s: equal value must be one JSON value: %w", name, err)
		}
	}
	names := slices.AppendSeq(slices.Collect(maps.Keys(fixtures)), maps.Keys(e.Files))
	if err := checkPaths(names); err != nil {
		return err
	}
	for name, f := range e.Files {
		_, fixture := fixtures[name]
		folder := strings.HasSuffix(name, "/")
		if folder && (f.Prefix != "" || f.Same || f.SHA256 != "") ||
			f.Prefix != "" && !prefix.MatchString(f.Prefix) ||
			f.SHA256 != "" && !digest.MatchString(f.SHA256) ||
			!f.Exists && (f.Prefix != "" || f.Same || f.SHA256 != "") ||
			f.Same && !fixture {
			return fmt.Errorf("%s: invalid expected file", name)
		}
	}
	return nil
}

func parseSingleJSON(raw json.RawMessage) (any, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var value any
	if err := dec.Decode(&value); err != nil {
		return nil, err
	}
	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("unexpected trailing JSON token")
	}
	return value, nil
}

// canonicalEqual returns deterministic JSON bytes and SHA-256 digest for Equal assertions.
// It uses json.Number to avoid float precision loss, so number spelling (1 vs 1.0 vs 1e0) affects the digest.
func canonicalEqual(equal map[string]json.RawMessage) ([]byte, string, error) {
	if len(equal) == 0 {
		return nil, "", nil
	}
	canonical := make(map[string]any, len(equal))
	for _, key := range slices.Sorted(maps.Keys(equal)) {
		value, err := parseSingleJSON(equal[key])
		if err != nil {
			return nil, "", fmt.Errorf("%s: %w", key, err)
		}
		canonical[key] = value
	}
	raw, err := json.Marshal(canonical)
	if err != nil {
		return nil, "", err
	}
	return raw, hash(raw), nil
}

func equalDigest(equal map[string]json.RawMessage) (string, error) {
	_, sum, err := canonicalEqual(equal)
	return sum, err
}

// checkFixtures accepts files and empty folders below the assertion folder.
func checkFixtures(fixtures map[string][]byte) error {
	for name, data := range fixtures {
		if strings.HasSuffix(name, "/") && len(data) != 0 {
			return fmt.Errorf("%s: a folder holds no bytes", name)
		}
	}
	return checkPaths(slices.Collect(maps.Keys(fixtures)))
}

// checkPaths accepts plain names joined by slashes, so no path can leave the assertion folder.
// A final slash names a folder. One name cannot be both a file and a folder.
func checkPaths(names []string) error {
	files := map[string]bool{}
	for _, name := range names {
		for part := range strings.SplitSeq(strings.TrimSuffix(name, "/"), "/") {
			if !fixtureName.MatchString(part) {
				return fmt.Errorf("%q: invalid file name", name)
			}
		}
		if !strings.HasSuffix(name, "/") {
			files[name] = true
		}
	}
	for _, name := range names {
		// path.Dir drops only the final slash of a folder, so a folder checks its own name too.
		for folder := path.Dir(name); folder != "."; folder = path.Dir(folder) {
			if files[folder] {
				return fmt.Errorf("%s: a file and a folder share this name", folder)
			}
		}
	}
	return nil
}

// localArg refuses a path that leaves the folder of the assertion.
func localArg(arg string) bool {
	if name, value, ok := strings.Cut(arg, "="); ok && strings.HasPrefix(name, "-") {
		arg = value
	}
	return !filepath.IsAbs(arg) && !strings.HasPrefix(arg, "~") && !slices.Contains(strings.Split(filepath.ToSlash(arg), "/"), "..")
}
