package client

import (
	"errors"
	"regexp"
	"strconv"
	"strings"
)

// Partition is one row of the table, in sectors.
type Partition struct {
	// Number is 0 for a row without one, such as a file system without a table.
	Number      int64
	Status      string
	Type        string
	First, Last int64
	Sectors     int64
	// Names holds the partition name and the file system label that testdisk shows.
	Names []string
	// Detail describes the file system, such as its block size.
	Detail string
}

// Protective is the status of the entry that covers a whole GPT disk. testdisk shows it alone when the GPT
// has no partition, or cannot be read.
const Protective = "protective"

const protectiveType = "EFI GPT"

type table struct {
	sectorSize int64
	partitions []Partition
}

const (
	tableHeader = "     Partition\t\t\tStart        End    Size in sectors\n"
	// rowLimit is just under the 198 bytes at which testdisk cuts a row, and so the bracket that ends a name.
	rowLimit = 190
)

var (
	errTable   = errors.New("the output is no partition table")
	sectorLine = regexp.MustCompile(`(?m)^Sector size:(\d+)$`)
	// row reads the fixed columns of aff_part_aux: number, letter, type, then three right-aligned numbers.
	row = regexp.MustCompile(`^( \d|\d{2,}|  ) ([P*EXLD ]) (.{20,}?)  ([ \d]{9}\d|\d{11,}) ([ \d]{9}\d|\d{11,}) ([ \d]{9}\d|\d{11,})( \[.*)?$`)
	// statuses names the letters of get_partition_status.
	statuses = map[string]string{
		"P": "primary", "*": "boot", "E": "extended", "X": "extended-link", "L": "logical", "D": "deleted", " ": "none",
	}
)

// parseTable reads the text of testdisk /list -lu for one image.
func parseTable(stdout []byte) (table, error) {
	head, body, found := strings.Cut(string(stdout), tableHeader)
	sizes := sectorLine.FindAllStringSubmatch(head, -1)
	body, ended := strings.CutSuffix(body, "\n")
	if !found || !ended || len(sizes) == 0 || body != "" && !strings.HasSuffix(body, "\n") {
		return table{}, errTable
	}
	var t table
	var err error
	if t.sectorSize, err = strconv.ParseInt(sizes[0][1], 10, 64); err != nil || t.sectorSize == 0 {
		return table{}, errTable
	}
	for _, size := range sizes {
		// The path of the image can hold such a line too.
		if size[1] != sizes[0][1] {
			return table{}, errTable
		}
	}
	var text string
	for line := range strings.Lines(body) {
		line = strings.TrimSuffix(line, "\n")
		if openName(text) {
			// The name in the image holds a line feed.
			text += "\n" + line
			t.partitions[len(t.partitions)-1].Names = names(text)
			continue
		}
		last := len(t.partitions) - 1
		if m := row.FindStringSubmatch(line); m != nil {
			p, err := partition(m)
			if err != nil {
				return table{}, err
			}
			text = line
			t.partitions = append(t.partitions, p)
			continue
		}
		detail, isDetail := strings.CutPrefix(line, "     ")
		if last < 0 || !isDetail || t.partitions[last].Detail != "" {
			return table{}, errTable
		}
		t.partitions[last].Detail = strings.ToValidUTF8(detail, "\uFFFD")
	}
	if openName(text) {
		return table{}, errTable
	}
	return t, nil
}

func partition(m []string) (Partition, error) {
	p := Partition{Status: statuses[m[2]], Type: strings.TrimSpace(m[3]), Names: names(m[0])}
	if number := strings.TrimSpace(m[1]); number != "" {
		n, err := strconv.ParseInt(number, 10, 64)
		if err != nil {
			return p, errTable
		}
		p.Number = n
	}
	for i, field := range []*int64{&p.First, &p.Last, &p.Sectors} {
		n, err := strconv.ParseInt(strings.TrimSpace(m[4+i]), 10, 64)
		if err != nil {
			return p, errTable
		}
		*field = n
	}
	if p.Type == protectiveType {
		p.Status = Protective
	}
	return p, nil
}

// openName reports a row whose name does not end on its line.
func openName(text string) bool {
	return strings.Contains(text, " [") && !strings.HasSuffix(text, "]") && len(text) < rowLimit
}

// names splits "[name] [label]" at the end of a row. The names are text of the image.
func names(text string) []string {
	_, inner, found := strings.Cut(text, " [")
	if !found {
		return []string{}
	}
	inner = strings.TrimSuffix(inner, "]")
	return strings.Split(strings.ToValidUTF8(inner, "\uFFFD"), "] [")
}
