package live

import (
	"path"
	"regexp"
	"strconv"
	"strings"
)

// A dry run may only describe the base name. The normal result declares the generated files.
func multipleDestinations(schema map[string]any) bool {
	props, _ := schema["properties"].(map[string]any)
	for _, key := range []string{"outputs", "parts", "volumes", "files"} {
		prop, _ := props[key].(map[string]any)
		if prop["type"] == "array" {
			return true
		}
	}
	return false
}

var (
	volumeNumber  = regexp.MustCompile(`^[0-9]+$`)
	numberPattern = regexp.MustCompile(`%([0-9]*)n`)
)

// Only a multi-file result can prove a generated sibling instead of the exact output.
func outputFile(output, file string, multiple bool) bool {
	output, file = path.Clean(output), path.Clean(file)
	if output == file {
		return true
	}
	if !multiple || path.Dir(output) != path.Dir(file) {
		return false
	}
	if suffix, ok := strings.CutPrefix(file, output+"."); ok && volumeNumber.MatchString(suffix) {
		return true
	}
	if m := numberPattern.FindStringSubmatchIndex(output); m != nil {
		n, ok := strings.CutPrefix(file, output[:m[0]])
		if !ok {
			return false
		}
		n, ok = strings.CutSuffix(n, output[m[1]:])
		width := output[m[2]:m[3]]
		return ok && volumeNumber.MatchString(n) && (width == "" || strconv.Itoa(len(n)) == width)
	}
	ext := path.Ext(output)
	stem := strings.TrimSuffix(output, ext)
	name := strings.TrimSuffix(file, ext)
	return strings.HasSuffix(file, ext) && strings.HasPrefix(name, stem+"-") && len(name) > len(stem)+1
}

// Same requires a fixture. An absent child cannot prove that the folder stayed unchanged.
func unchangedChild(output, file string) bool {
	parent := path.Clean(output)
	return parent != "." && strings.HasPrefix(path.Clean(file), parent+"/")
}
