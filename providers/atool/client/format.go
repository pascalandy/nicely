package client

import (
	"slices"
	"strings"
)

// format is one archive type of atool, with the programs that atool starts for it.
type format struct {
	name string
	// aliases are more extensions that atool gives this format.
	aliases []string
	// readers and writers are the helpers. A format without writers is read only.
	readers, writers []string
	// shape names the text of a listing. A stream holds one file and has none.
	shape string
	// links tells that the format keeps a link instead of what it names.
	links bool
	// noCat tells that atool prints no member of this format.
	noCat bool
}

func tarOf(name, helper string, aliases ...string) format {
	return format{name: name, aliases: aliases, readers: []string{"tar", helper}, writers: []string{"tar", helper}, shape: "tar", links: true}
}

func streamOf(name, helper string) format {
	return format{name: name, readers: []string{helper}, writers: []string{helper}}
}

// formats follows the order of a search: a longer extension comes before the shorter one that ends it.
var formats = []format{
	tarOf("tar.gz", "gzip", "tgz"), tarOf("tar.bz2", "bzip2", "tbz2"), tarOf("tar.xz", "xz", "txz"),
	tarOf("tar.lzma", "lzma", "tlzma"), tarOf("tar.lzo", "lzop", "tzo"), tarOf("tar.7z", "7z", "t7z"),
	{name: "tar.z", aliases: []string{"tz"}, readers: []string{"tar", "gzip"}, shape: "tar", links: true},
	{name: "tar", readers: []string{"tar"}, writers: []string{"tar"}, shape: "tar", links: true},
	{name: "zip", readers: []string{"unzip"}, writers: []string{"zip", "unzip"}, shape: "zip"},
	{name: "jar", aliases: []string{"war"}, readers: []string{"unzip"}, writers: []string{"zip", "unzip"}, shape: "zip"},
	{name: "7z", readers: []string{"7z"}, writers: []string{"7z"}, shape: "7z"},
	{name: "rar", readers: []string{"unrar"}, shape: "rar"},
	{name: "cpio", readers: []string{"cat", "cpio"}, writers: []string{"find", "cpio"}, shape: "cpio", links: true, noCat: true},
	{name: "a", readers: []string{"ar"}, writers: []string{"ar"}, shape: "ar"},
	streamOf("gz", "gzip"), streamOf("bz2", "bzip2"), streamOf("xz", "xz"), streamOf("lzma", "lzma"),
	{name: "lzo", readers: []string{"lzop"}, writers: []string{"lzop"}, noCat: true},
	{name: "z", readers: []string{"gzip"}},
}

func (f format) stream() bool { return f.shape == "" }

// splitName finds the format of a file name, in any case, as atool does.
func splitName(name string) (stem string, f format, known bool) {
	lower := strings.ToLower(name)
	for _, f := range formats {
		for _, ext := range append([]string{f.name}, f.aliases...) {
			if strings.HasSuffix(lower, "."+ext) {
				return name[:len(name)-len(ext)-1], f, true
			}
		}
	}
	return name, format{}, false
}

func parseFormat(text string) (format, error) {
	stem, f, known := splitName("." + strings.TrimPrefix(text, "."))
	if !known || stem != "" {
		return f, invalid("format", "invalid --format value")
	}
	return f, nil
}

// writable checks that the provider can make this format.
func (f format) writable(path string) error {
	if len(f.writers) == 0 {
		return fail(CodeUnsupported, "no_write", path)
	}
	return nil
}

// checkMember refuses a member name that a helper would read as an option, a list file, or a pattern.
func (f format) checkMember(name string) error {
	if name == "" || strings.HasPrefix(name, "-") || strings.HasPrefix(name, "@") {
		return invalid("member", "a member name cannot be empty or start with - or @")
	}
	if !slices.Contains([]string{"tar", "ar"}, f.shape) && strings.ContainsAny(name, `*?[]\`) {
		return invalid("member", "a member name of this format cannot hold a pattern character")
	}
	return nil
}

// Stem gives the name of an archive without its extension.
func Stem(name string) string {
	stem, _, _ := splitName(name)
	return stem
}
