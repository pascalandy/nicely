// Package client runs vdirsyncer on private copies of local collections.
package client

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/pascalandy/nicely/sdk/platform"
)

type Pair struct {
	Root, Extension string
	Left, Right     int
	unsafeUID       bool
}

// Resolve the physical parent before joining paths. In particular a symlink
// followed by .. must be walked, even if the parent appears redundant.
func physical(path string) (string, error) {
	if path == "" || path == "-" {
		return "", ErrInput
	}
	p, err := filepath.EvalSymlinks(path)
	if err != nil {
		return "", err
	}
	return filepath.Abs(p)
}

func destination(input, output string) (string, error) {
	if !utf8.ValidString(output) {
		return "", ErrOutput
	}
	dir, name := filepath.Split(output)
	if dir == "" {
		dir = "."
	}
	parent, err := physical(dir)
	if err != nil || name == "" || name == "." || name == ".." || name == "-" {
		return "", ErrOutput
	}
	info, err := os.Stat(parent)
	if err != nil || !info.IsDir() || parent == input || strings.HasPrefix(parent, input+"/") {
		return "", ErrOutput
	}
	path := filepath.Join(parent, name)
	if _, err = os.Lstat(path); !errors.Is(err, fs.ErrNotExist) {
		return "", ErrOutput
	}
	return path, nil
}

// Inspect accepts only the pair layout. Never copy links, hooks, or configs.
func Inspect(path string) (Pair, error) {
	root, err := physical(path)
	if err != nil || !utf8.ValidString(root) {
		return Pair{}, ErrInput
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		return Pair{}, ErrInput
	}
	p := Pair{Root: root}
	for _, e := range entries {
		name := e.Name()
		if !e.IsDir() || (name != "left" && name != "right" && name != "status") {
			return Pair{}, ErrInput
		}
	}
	for _, name := range []string{"left", "right", "status"} {
		if err := inspectSubdir(root, name, &p); err != nil {
			return Pair{}, err
		}
	}
	if p.Extension == "" {
		p.Extension = ".ics"
	}
	return p, nil
}

func inspectSubdir(root, name string, p *Pair) error {
	dir := filepath.Join(root, name)
	files, err := os.ReadDir(dir)
	if name == "status" && errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return ErrInput
	}
	for _, f := range files {
		file := filepath.Join(dir, f.Name())
		if !f.Type().IsRegular() || platform.CheckRegularInput(file) != nil {
			return ErrInput
		}
		if name == "status" {
			if !validStatusFile(f.Name(), file) {
				return ErrInput
			}
			continue
		}
		if isMetaName(f.Name()) {
			if !validMetaFile(file) {
				return ErrInput
			}
			continue
		}
		ext := filepath.Ext(file)
		if (ext != ".ics" && ext != ".vcf") || (p.Extension != "" && p.Extension != ext) || strings.HasPrefix(f.Name(), ".") || !p.validItem(file, ext) {
			return ErrInput
		}
		p.Extension = ext
		if name == "left" {
			p.Left++
		} else {
			p.Right++
		}
	}
	return nil
}

func isMetaName(name string) bool {
	return name == "displayname" || name == "color" || name == "description"
}

func validMetaFile(path string) bool {
	data, err := os.ReadFile(path)
	return err == nil && utf8.Valid(data) && bytes.IndexByte(data, 0) < 0
}

func validStatusFile(name, path string) bool {
	switch name {
	case "demo.collections":
		return validCacheFile(path)
	case "demo.items":
		return validSQLiteFile(path)
	case "demo.metadata":
		_, ok := parseMetadataFile(path)
		return ok
	default:
		return false
	}
}

func validCacheFile(path string) bool {
	data, err := os.ReadFile(path)
	if err != nil || !utf8.Valid(data) || bytes.IndexByte(data, 0) >= 0 {
		return false
	}
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return false
	}
	var raw map[string]json.RawMessage
	if json.Unmarshal(data, &raw) != nil || len(raw) != 2 {
		return false
	}
	keyRaw, okKey := raw["cache_key"]
	colsRaw, okCols := raw["collections"]
	if !okKey || !okCols {
		return false
	}
	keyTrimmed := bytes.TrimSpace(keyRaw)
	if len(keyTrimmed) == 0 || keyTrimmed[0] != '"' {
		return false
	}
	var key string
	if json.Unmarshal(keyTrimmed, &key) != nil || key == "" || !utf8.ValidString(key) || strings.IndexByte(key, 0) >= 0 {
		return false
	}
	var collections []json.RawMessage
	if json.Unmarshal(colsRaw, &collections) != nil || len(collections) != 1 {
		return false
	}
	var compact bytes.Buffer
	return json.Compact(&compact, collections[0]) == nil && compact.String() == `[null,[{"collection":null},{"collection":null}]]`
}

func parseMetadataFile(path string) (map[string]string, bool) {
	data, err := os.ReadFile(path)
	if err != nil || !utf8.Valid(data) || bytes.IndexByte(data, 0) >= 0 {
		return nil, false
	}
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return nil, false
	}
	var raw map[string]json.RawMessage
	if json.Unmarshal(data, &raw) != nil || raw == nil {
		return nil, false
	}
	meta := make(map[string]string, len(raw))
	for key, val := range raw {
		if !isMetaName(key) {
			return nil, false
		}
		v := bytes.TrimSpace(val)
		if len(v) == 0 || v[0] != '"' {
			return nil, false
		}
		var s string
		if json.Unmarshal(v, &s) != nil || !utf8.ValidString(s) || strings.IndexByte(s, 0) >= 0 {
			return nil, false
		}
		meta[key] = s
	}
	return meta, true
}

// validSQLiteFile verifies the SQLite 3 database header invariants, page size, and page-aligned file size.
func validSQLiteFile(path string) bool {
	data, err := os.ReadFile(path)
	if err != nil || len(data) < 100 || !bytes.HasPrefix(data, []byte("SQLite format 3\x00")) {
		return false
	}
	rawPageSize := binary.BigEndian.Uint16(data[16:18])
	pageSize := int(rawPageSize)
	if rawPageSize == 1 {
		pageSize = 65536
	}
	if pageSize < 512 || pageSize > 65536 || (pageSize&(pageSize-1)) != 0 {
		return false
	}
	if (data[18] != 1 && data[18] != 2) || (data[19] != 1 && data[19] != 2) {
		return false
	}
	// SQLite requires at least 480 usable bytes after the reserved area.
	if pageSize-int(data[20]) < 480 {
		return false
	}
	if data[21] != 64 || data[22] != 32 || data[23] != 32 {
		return false
	}
	if enc := binary.BigEndian.Uint32(data[56:60]); enc < 1 || enc > 3 {
		return false
	}
	if len(data) < pageSize || len(data)%pageSize != 0 {
		return false
	}
	if pages := binary.BigEndian.Uint32(data[28:32]); pages != 0 {
		if int64(pages)*int64(pageSize) != int64(len(data)) {
			return false
		}
	}
	return true
}

func (p *Pair) validItem(path, ext string) bool {
	data, err := os.ReadFile(path)
	if err != nil || !utf8.Valid(data) || bytes.IndexByte(data, 0) >= 0 {
		return false
	}
	kind := "VCALENDAR"
	if ext == ".vcf" {
		kind = "VCARD"
	}
	rawLines := bytes.Split(data, []byte("\n"))
	var stack []string
	rootClosed := false
	props := 0
	for i := 0; i < len(rawLines); i++ {
		line := bytes.TrimSuffix(rawLines[i], []byte("\r"))
		firstLen := len(line)
		if continuation(line) {
			return false
		}
		// Both formats allow a property to fold before its first colon.
		for i+1 < len(rawLines) && continuation(rawLines[i+1]) {
			if len(line) == 0 {
				return false
			}
			i++
			line = append(line, bytes.TrimSuffix(rawLines[i][1:], []byte("\r"))...)
		}
		if len(bytes.TrimSpace(line)) == 0 {
			continue
		}
		if rootClosed {
			return false
		}
		colon := bytes.IndexByte(line, ':')
		if colon <= 0 {
			return false
		}
		key := line[:colon]
		property, params, _ := bytes.Cut(key, []byte(";"))
		name := property[bytes.LastIndexByte(property, '.')+1:]
		// vdirsyncer 0.21.0 looks for a literal UID prefix before unfolding its value.
		if bytes.EqualFold(name, []byte("UID")) && (colon >= firstLen ||
			!bytes.Equal(property, []byte("UID")) || bytes.Count(params, []byte(`"`))%2 != 0 ||
			len(bytes.TrimSpace(line[colon+1:])) == 0) {
			p.unsafeUID = true
		}
		begin := bytes.EqualFold(key, []byte("BEGIN"))
		end := bytes.EqualFold(key, []byte("END"))
		if !begin && !end {
			if len(stack) == 0 {
				return false
			}
			props++
			continue
		}
		val := string(bytes.TrimSpace(line[colon+1:]))
		if !validComponentName(val) {
			return false
		}
		val = strings.ToUpper(val)
		if len(stack) == 0 {
			if !begin || val != kind {
				return false
			}
			stack = append(stack, kind)
			continue
		}
		if begin {
			if ext == ".vcf" {
				return false
			}
			stack = append(stack, val)
		} else {
			if stack[len(stack)-1] != val {
				return false
			}
			stack = stack[:len(stack)-1]
			if len(stack) == 0 {
				rootClosed = true
			}
		}
	}
	return rootClosed && len(stack) == 0 && props > 0
}

func continuation(line []byte) bool {
	return len(line) > 0 && (line[0] == ' ' || line[0] == '\t')
}

func validComponentName(name string) bool {
	if name == "" {
		return false
	}
	for i := range len(name) {
		c := name[i]
		if (c < 'A' || c > 'Z') && (c < 'a' || c > 'z') && (c < '0' || c > '9') && c != '-' {
			return false
		}
	}
	return true
}

func inspectFor(path, verb string) (Pair, error) {
	p, err := Inspect(path)
	if err == nil && verb == "sync" && p.unsafeUID {
		return Pair{}, ErrUID
	}
	return p, err
}
