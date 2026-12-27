package client

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha512"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

type (
	object     = map[string]any
	dependency struct{ ref, version, integrity string }
	project    struct {
		manifest object
		packages map[string]dependency
	}
)

var (
	packageName    = regexp.MustCompile(`^[a-z][a-z0-9._-]*$`)
	archiveName    = regexp.MustCompile(`^([a-zA-Z0-9_-][a-zA-Z0-9._-]*/)*[a-zA-Z0-9_-][a-zA-Z0-9._-]*\.tgz$`)
	packageVersion = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+([-+][0-9A-Za-z.-]+)?$`)
)

// Reject ambiguous keys before giving a second parser the same document.
func unique(dec *json.Decoder) bool {
	tok, err := dec.Token()
	if err != nil {
		return false
	}
	if tok != json.Delim('{') && tok != json.Delim('[') {
		return true
	}
	seen := map[string]bool{}
	for dec.More() {
		if tok == json.Delim('{') {
			key, err := dec.Token()
			s, ok := key.(string)
			if err != nil || !ok || seen[s] {
				return false
			}
			seen[s] = true
		}
		if !unique(dec) {
			return false
		}
	}
	_, err = dec.Token()
	return err == nil
}

func document(b []byte) object {
	var m object
	if !json.Valid(b) || !unique(json.NewDecoder(bytes.NewReader(b))) {
		return nil
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	if dec.Decode(&m) != nil {
		return nil
	}
	return m
}

func localManifest(b []byte, leaf bool) object {
	m := document(b)
	for _, key := range []string{"workspaces", "overrides", "resolutions", "patchedDependencies", "devDependencies", "peerDependencies", "optionalDependencies", "bundledDependencies", "bundleDependencies", "catalog", "catalogs", "trustedDependencies"} {
		if _, ok := m[key]; ok {
			return nil
		}
	}
	if deps, ok := m["dependencies"]; ok {
		d, ok := deps.(object)
		if !ok || leaf && len(d) > 0 {
			return nil
		}
	}
	if leaf && m["bin"] != nil {
		return nil
	}
	return m
}

func readArchive(dir, ref string) (string, dependency) {
	path := strings.TrimPrefix(strings.TrimPrefix(ref, "file:"), "./")
	if !archiveName.MatchString(path) {
		return "", dependency{}
	}
	b, err := os.ReadFile(filepath.Join(dir, path))
	if err != nil {
		return "", dependency{}
	}
	gz, err := gzip.NewReader(bytes.NewReader(b))
	if err != nil {
		return "", dependency{}
	}
	defer func() { _ = gz.Close() }()
	tr := tar.NewReader(gz)
	seen := map[string]bool{}
	var m object
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil || !strings.HasPrefix(h.Name, "package/") || !fs.ValidPath(strings.TrimSuffix(h.Name, "/")) || strings.ContainsAny(h.Name, "\\:") || seen[h.Name] || h.Typeflag != tar.TypeDir && h.Typeflag != tar.TypeReg {
			return "", dependency{}
		}
		seen[h.Name] = true
		if h.Name == "package/package.json" {
			data, err := io.ReadAll(tr)
			if err != nil {
				return "", dependency{}
			}
			m = localManifest(data, true)
		}
	}
	padding, err := io.ReadAll(gz)
	name, _ := m["name"].(string)
	version, _ := m["version"].(string)
	if err != nil || len(bytes.Trim(padding, "\x00")) != 0 || !packageName.MatchString(name) || !packageVersion.MatchString(version) {
		return "", dependency{}
	}
	sum := sha512.Sum512(b)
	return name, dependency{ref, version, "sha512-" + base64.StdEncoding.EncodeToString(sum[:])}
}

func readProject(dir string) (project, bool) {
	b, err := os.ReadFile(filepath.Join(dir, "package.json"))
	p := project{localManifest(b, false), map[string]dependency{}}
	if name, _ := p.manifest["name"].(string); err != nil || !packageName.MatchString(name) {
		return p, false
	}
	if v, present := p.manifest["version"]; present {
		if version, ok := v.(string); !ok || !packageVersion.MatchString(version) {
			return p, false
		}
	}
	deps, _ := p.manifest["dependencies"].(object)
	for name, value := range deps {
		ref, _ := value.(string)
		if !strings.HasPrefix(ref, "./") && !strings.HasPrefix(ref, "file:") {
			return p, false
		}
		got, d := readArchive(dir, ref)
		if got == "" || got != name {
			return p, false
		}
		p.packages[name] = d
	}
	return p, true
}
