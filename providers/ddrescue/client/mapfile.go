package client

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"regexp"
	"strconv"
	"strings"
)

// mapLimit bounds the size of a map that the provider reads.
const mapLimit = 64_000_000

// Range is a part of a file, from Start up to but not including End.
type Range struct{ Start, End int64 }

// Block is one line of a map: a part of the input and its status character.
type Block struct {
	Range
	Status byte
}

// mapNumber is the syntax of a C++ integer constant, as the manual says. ddrescue refuses separators in a map.
var mapNumber = regexp.MustCompile(`^(0[xX][0-9a-fA-F]+|[0-9]+)$`)

func mapInt(word string) (int64, bool) {
	if !mapNumber.MatchString(word) {
		return 0, false
	}
	n, err := strconv.ParseInt(word, 0, 64)
	return n, err == nil
}

func isASCIISpace(b byte) bool {
	return b == ' ' || b == '\t' || b == '\v' || b == '\f' || b == '\r'
}

// asciiFields splits a map line on C isspace() bytes, excluding '\n'.
// GNU ddrescue parses mapfiles in the C locale and rejects Unicode spaces like U+00A0.
func asciiFields(line string) []string {
	var words []string
	for i := 0; i < len(line); {
		for i < len(line) && isASCIISpace(line[i]) {
			i++
		}
		start := i
		for i < len(line) && !isASCIISpace(line[i]) {
			i++
		}
		if start < i {
			words = append(words, line[start:i])
		}
	}
	return words
}

// parseMap reads a map with the rules of the chapter Mapfile structure. It joins neighbors of one status, as ddrescue does.
func parseMap(data []byte) ([]Block, error) {
	var blocks []Block
	status := false
	for i, line := range strings.Split(string(data), "\n") {
		words := asciiFields(line)
		for n, word := range words {
			if word[0] == '#' {
				words = words[:n]
				break
			}
		}
		if len(words) == 0 {
			continue
		}
		if !status {
			if !statusLine(words) {
				return nil, fmt.Errorf("line %d is not a status line", i+1)
			}
			status = true
			continue
		}
		if len(words) != 3 || len(words[2]) != 1 || !strings.Contains("?*/-+", words[2]) {
			return nil, fmt.Errorf("line %d is not a block", i+1)
		}
		pos, posOK := mapInt(words[0])
		size, sizeOK := mapInt(words[1])
		if !posOK || !sizeOK || size == 0 || size > math.MaxInt64-pos {
			return nil, fmt.Errorf("line %d has a wrong position or size", i+1)
		}
		last := len(blocks) - 1
		if last >= 0 && blocks[last].End != pos {
			return nil, fmt.Errorf("line %d does not follow the block before it", i+1)
		}
		if last >= 0 && blocks[last].Status == words[2][0] {
			blocks[last].End += size
			continue
		}
		blocks = append(blocks, Block{Range{pos, pos + size}, words[2][0]})
	}
	if len(blocks) == 0 {
		return nil, errors.New("it has no block")
	}
	return blocks, nil
}

// statusLine accepts a status line, whose pass number older releases omit.
func statusLine(words []string) bool {
	if len(words) < 2 || len(words) > 3 || len(words[1]) != 1 || !strings.Contains("?*%/-FG+", words[1]) {
		return false
	}
	if len(words) == 3 {
		if pass, err := strconv.ParseInt(words[2], 10, 32); err != nil || pass < 1 {
			return false
		}
	}
	_, ok := mapInt(words[0])
	return ok
}

// readMap reads the map of a user.
func readMap(path string) ([]Block, error) {
	data, err := readLimited(path)
	if err != nil {
		return nil, &Refusal{Code: CodeInvalidMap, Path: path, Err: err}
	}
	blocks, err := parseMap(data)
	if err != nil {
		return nil, &Refusal{Code: CodeInvalidMap, Path: path, Err: err}
	}
	return blocks, nil
}

func readLimited(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.LimitReader(f, mapLimit+1))
	if err == nil && len(data) > mapLimit {
		err = fmt.Errorf("it is larger than %d bytes", mapLimit)
	}
	return data, err
}

// cleanMap reads a new map and removes the command-line and timestamp comments.
// A line end in a path spreads the command line over several lines and breaks the map.
// Removing start and current timestamps keeps the cleaned map deterministic across runs.
func cleanMap(path string) ([]Block, error) {
	data, err := readLimited(path)
	if err != nil {
		return nil, failed(err)
	}
	if start := bytes.Index(data, []byte("# Command line:")); start >= 0 {
		size := bytes.LastIndex(data, []byte("\n# Start time:")) + 1 - start
		if size <= 0 {
			return nil, failed(errors.New("the comments of the new map have another shape"))
		}
		data = append(data[:start:start], data[start+size:]...)
	}
	data = stripTimeComments(data)
	blocks, err := parseMap(data)
	if err != nil {
		return nil, failed(fmt.Errorf("the new map is not valid: %w", err))
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return nil, failed(err)
	}
	return blocks, nil
}

func stripTimeComments(data []byte) []byte {
	var out bytes.Buffer
	out.Grow(len(data))
	for len(data) > 0 {
		line := data
		if nl := bytes.IndexByte(data, '\n'); nl >= 0 {
			line, data = data[:nl+1], data[nl+1:]
		} else {
			data = nil
		}
		if bytes.HasPrefix(line, []byte("# Start time:")) || bytes.HasPrefix(line, []byte("# Current time:")) {
			continue
		}
		out.Write(line)
	}
	return out.Bytes()
}

// withStatus gives the parts of a map whose status is one of the given characters.
func withStatus(blocks []Block, statuses string) []Range {
	var found []Range
	for _, b := range blocks {
		if strings.IndexByte(statuses, b.Status) < 0 {
			continue
		}
		if last := len(found) - 1; last >= 0 && found[last].End == b.Start {
			found[last].End = b.End
			continue
		}
		found = append(found, b.Range)
	}
	return found
}

// intersect gives the parts that two sorted lists share.
func intersect(a, b []Range) []Range {
	var shared []Range
	for len(a) > 0 && len(b) > 0 {
		if part := (Range{max(a[0].Start, b[0].Start), min(a[0].End, b[0].End)}); part.Start < part.End {
			shared = append(shared, part)
		}
		if a[0].End < b[0].End {
			a = a[1:]
		} else {
			b = b[1:]
		}
	}
	return shared
}

// subtract gives the parts of a that are not in b.
func subtract(a, b []Range) []Range {
	var gaps []Range
	start := int64(0)
	for _, part := range b {
		if start < part.Start {
			gaps = append(gaps, Range{start, part.Start})
		}
		start = part.End
	}
	return intersect(a, append(gaps, Range{start, math.MaxInt64}))
}

func total(parts []Range) int64 {
	var size int64
	for _, p := range parts {
		size += p.End - p.Start
	}
	return size
}
