package client

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Archive checks one archive and counts its content.
func (c *Client) Archive(path string) (Counts, error) {
	if err := checkInput(path, false); err != nil {
		return Counts{}, err
	}
	return c.Test(path)
}

// mismatch is the line of a file that differs from its checksum.
var mismatch = regexp.MustCompile(`(?m)^ERROR: CRC Failed : (.+)$`)

// VerifyChecksums reads each file that a checksum file names, from the folder of that checksum file.
func (c *Client) VerifyChecksums(path string) (Counts, error) {
	if err := checkInput(path, false); err != nil {
		return Counts{}, err
	}
	r, err := c.run(nil, "t", "-thash", "-spd", "--", path)
	if err != nil {
		return Counts{}, err
	}
	if m := mismatch.FindStringSubmatch(r.stderr); r.exit != 0 && m != nil {
		return Counts{}, fail(CodeChecksumMismatch, m[1])
	}
	if m := missing.FindStringSubmatch(r.stderr); r.exit != 0 && m != nil {
		return Counts{}, fail(CodeFileNotFound, m[1])
	}
	if r.exit != 0 {
		return Counts{}, mapFailure(path, r)
	}
	return summary(r.stdout)
}

// missing is the line of a listed file that is gone.
var missing = regexp.MustCompile(`(?m)^ERROR: Cannot open input file : errno=2 : [^:]+ : (.+)$`)

// Hashed is one file with its hash.
type Hashed struct {
	Path, Hash string
	Size       int64
}

// Algorithms gives the name that 7z knows for each value of --algorithm.
var Algorithms = map[string]string{
	"crc32": "CRC32", "crc64": "CRC64", "xxh64": "XXH64", "md5": "MD5", "sha1": "SHA1", "sha256": "SHA256",
	"sha384": "SHA384", "sha512": "SHA512", "sha3-256": "SHA3-256", "blake2sp": "BLAKE2sp",
}

// Hash hashes each file, and each file below a folder.
func (c *Client) Hash(paths []string, algorithm string) ([]Hashed, error) {
	name, ok := Algorithms[algorithm]
	if !ok {
		return nil, usage("algorithm", algorithm)
	}
	if err := checkInputs(paths, false); err != nil {
		return nil, err
	}
	r, err := c.must(paths[0], append([]string{"h", "-scrc" + name, "-spd", "--"}, paths...)...)
	if err != nil {
		return nil, err
	}
	return parseHashes(string(r.stdout), checksum["."+algorithm])
}

// parseHashes reads the table between its two rules. The columns of a row have the width of the first rule.
func parseHashes(text string, digits int) ([]Hashed, error) {
	rule := strings.Repeat("-", digits) + " ------------- "
	parts := strings.Split("\n"+text, "\n"+rule)
	if len(parts) != 3 {
		return nil, broken("7z hash table")
	}
	size, name := digits+1, digits+1+13+2
	files := []Hashed{}
	for i, row := range strings.Split(parts[1], "\n") {
		if i == 0 {
			continue
		}
		if len(row) <= name {
			return nil, broken("7z hash row")
		}
		raw := strings.TrimSpace(row[size : name-2])
		if raw == "" {
			continue // A folder has no size and no hash.
		}
		n, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || strings.ContainsAny(row[:digits], " -") {
			return nil, broken("7z hash row")
		}
		files = append(files, Hashed{Path: row[name:], Hash: strings.ToLower(row[:digits]), Size: n})
	}
	if int64(len(files)) != number(filesLine, []byte(text), 1) {
		return nil, broken("7z hash count")
	}
	return files, nil
}

// Capability is a format, a codec, or a hash that this 7z holds.
type Capability struct {
	Name         string
	Read, Create bool
}

// Capabilities is what this 7z can do.
type Capabilities struct{ Formats, Codecs, Hashes []Capability }

var (
	// A row starts with the library, a C when 7z creates the format, and its other abilities.
	formatRow = regexp.MustCompile(`^ [ \d] ([C ])\S{22}(?: \S{5})?  ([A-Za-z\d]+)(?: |$)`)
	codecRow  = regexp.MustCompile(`^ [ \d]{2}[ \d]([E ])([D ])[F ] +[\dA-F]+ (\S+)$`)
	hashRow   = regexp.MustCompile(`^ [ \d] +\d+ +[\dA-F]+ (\S+)$`)
)

// Formats reads the three tables of the command i.
func (c *Client) Formats() (Capabilities, error) {
	r, err := c.must("", "i")
	if err != nil {
		return Capabilities{}, err
	}
	return parseCapabilities(string(r.stdout))
}

func parseCapabilities(text string) (Capabilities, error) {
	var all Capabilities
	part := ""
	for line := range strings.Lines(text) {
		line = strings.TrimRight(line, "\n")
		if strings.HasSuffix(line, ":") && !strings.HasPrefix(line, " ") {
			part = line
			continue
		}
		if strings.TrimSpace(line) == "" {
			part = ""
			continue
		}
		switch part {
		case "Formats:":
			m := formatRow.FindStringSubmatch(line)
			if m == nil {
				return Capabilities{}, broken("7z format row")
			}
			all.Formats = append(all.Formats, Capability{m[2], true, m[1] == "C"})
		case "Codecs:":
			m := codecRow.FindStringSubmatch(line)
			if m == nil {
				return Capabilities{}, broken("7z codec row")
			}
			all.Codecs = append(all.Codecs, Capability{m[3], m[2] == "D", m[1] == "E"})
		case "Hashers:":
			m := hashRow.FindStringSubmatch(line)
			if m == nil {
				return Capabilities{}, broken("7z hash row")
			}
			if !slices.ContainsFunc(all.Hashes, func(h Capability) bool { return h.Name == m[1] }) {
				all.Hashes = append(all.Hashes, Capability{m[1], true, true})
			}
		}
	}
	if len(all.Formats) == 0 || len(all.Codecs) == 0 || len(all.Hashes) == 0 {
		return Capabilities{}, broken("7z format tables")
	}
	return all, nil
}

// Speed is the average of a benchmark. A rate is in KiB per second, and a rating is in MIPS.
type Speed struct{ CompressRate, CompressRating, DecompressRate, DecompressRating, Rating int64 }

var (
	averageRow = regexp.MustCompile(`(?m)^Avr: +(\d+) +\d+ +\d+ +(\d+) +\| +(\d+) +\d+ +\d+ +(\d+)$`)
	totalRow   = regexp.MustCompile(`(?m)^Tot: +\d+ +\d+ +(\d+)$`)
)

// Benchmark measures LZMA in memory. The dictionary is a power of two, such as 22 for 4 MiB.
func (c *Client) Benchmark(passes, threads, dictionary int) (Speed, error) {
	r, err := c.must("", "b", strconv.Itoa(passes), fmt.Sprintf("-mmt=%d", threads), fmt.Sprintf("-md=%d", dictionary))
	if err != nil {
		return Speed{}, err
	}
	return parseSpeed(r.stdout)
}

func parseSpeed(text []byte) (Speed, error) {
	average, total := averageRow.FindSubmatch(text), totalRow.FindSubmatch(text)
	if average == nil || total == nil {
		return Speed{}, broken("7z benchmark")
	}
	var n [5]int64
	for i, raw := range append(average[1:], total[1]) {
		v, err := strconv.ParseInt(string(raw), 10, 64)
		if err != nil || v == 0 {
			return Speed{}, broken("7z benchmark")
		}
		n[i] = v
	}
	return Speed{n[0], n[1], n[2], n[3], n[4]}, nil
}
