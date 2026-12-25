package client

import (
	"regexp"
	"slices"
	"strings"
)

var (
	tagForm    = regexp.MustCompile(`^(?:[0-9A-Za-z_][0-9A-Za-z_-]*:)*[0-9A-Za-z_*?][0-9A-Za-z_*?-]*#?$`)
	groupForm  = regexp.MustCompile(`^[0-9A-Za-z_][0-9A-Za-z_-]*$`)
	shiftForm  = regexp.MustCompile(`^[+-]?\d+(:\d+){0,2}(\.\d+)?( \d+(:\d+){0,2}(\.\d+)?)?$`)
	syncForm   = regexp.MustCompile(`^[+-]?\d+(:\d+){0,2}(\.\d+)?$`)
	offsetForm = regexp.MustCompile(`^(Z|[+-]\d{2}:\d{2})$`)
	// braceCode finds an expression in the braces of a template, which ExifTool runs as Perl code.
	braceCode = regexp.MustCompile(`\$\{[^}]*;`)
)

// fileTags name, move, link, or describe a file of the system instead of its metadata.
// The other names are options of ExifTool that take a value after "=".
var fileTags = []string{
	"filename", "directory", "hardlink", "symlink", "testname", "geotag", "geotime", "geosync",
	"filemodifydate", "filecreatedate", "fileaccessdate", "fileinodechangedate", "filepermissions", "fileuserid", "filegroupid",
	"csv", "j", "json", "tagsfromfile", "alltagsfromfile", "addtagsfromfile",
}

// readArg returns the option that selects a tag. The group All keeps a plain name,
// such as "csv", from becoming an option of ExifTool.
func readArg(tag string) (string, error) {
	if !tagForm.MatchString(tag) || strings.HasPrefix(strings.ToLower(tag), "progress:") {
		return "", tagInvalid(tag)
	}
	if !strings.Contains(tag, ":") {
		tag = "All:" + tag
	}
	return "-" + tag, nil
}

func readArgs(tags []string) ([]string, error) {
	var args []string
	for _, tag := range tags {
		arg, err := readArg(tag)
		if err != nil {
			return nil, err
		}
		args = append(args, arg)
	}
	return args, nil
}

// checkSourceTag accepts a tag to copy, also with a wildcard, but never a tag of the file system.
func checkSourceTag(tag string) error {
	name := strings.ToLower(strings.TrimSuffix(tag[strings.LastIndex(tag, ":")+1:], "#"))
	if !tagForm.MatchString(tag) || strings.HasPrefix(strings.ToLower(tag), "progress:") || slices.Contains(fileTags, name) {
		return tagInvalid(tag)
	}
	return nil
}

// checkWriteTag accepts one exact tag that lives in the metadata of a file.
func checkWriteTag(tag string) error {
	name := strings.TrimSuffix(tag[strings.LastIndex(tag, ":")+1:], "#")
	if strings.ContainsAny(tag, "*?") || strings.EqualFold(name, "all") {
		return tagInvalid(tag)
	}
	return checkSourceTag(tag)
}

// split cuts TAG=VALUE. A value may hold more equal signs, and may be empty.
func split(pair string) (string, string, error) {
	tag, value, ok := strings.Cut(pair, "=")
	if !ok || strings.ContainsRune(value, 0) {
		return "", "", usage("assignment", pair)
	}
	return tag, value, checkWriteTag(tag)
}
