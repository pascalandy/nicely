package client

import (
	"bufio"
	"encoding/csv"
	"errors"
	"io"
	"os"
	"slices"
	"strconv"
	"strings"
)

// checkKey refuses a key of qsv diff that several rows of one file share. qsv then loses rows and exits 0 (sources/qsv-failures.txt).
func (j *job) checkKey() error {
	if strings.Fields(j.op.Call)[0] != "diff" {
		return nil
	}
	var columns []int
	for _, name := range []string{"in1", "in2"} {
		plain := j.ws.path("tmp", name+".csv")
		if _, err := j.exec(j.program([]string{"input", "--output=" + plain, "--", j.req.Args[name]})); err != nil {
			return err
		}
		f, err := os.Open(plain)
		if err != nil {
			return &RuntimeError{Detail: err.Error()}
		}
		repeated, err := repeatedKey(f, j.req.Args["key"], &columns)
		_ = f.Close()
		if err != nil {
			return err
		}
		if repeated != "" {
			return &InvalidRequestError{Detail: "several rows of " + j.staged[j.req.Args[name]] + " have the key " + repeated}
		}
	}
	return nil
}

// repeatedKey returns the first key that a file holds twice. The header of the first file gives the places of the
// columns for both files, as in qsv. A column that a file does not have is refused, because qsv then finds no difference.
func repeatedKey(file io.Reader, key string, columns *[]int) (string, error) {
	r := csv.NewReader(bufio.NewReader(file))
	r.FieldsPerRecord = -1
	header, err := r.Read()
	if errors.Is(err, io.EOF) {
		return "", nil
	}
	if err != nil {
		return "", malformed("CSV")
	}
	if *columns == nil {
		if *columns, err = places(header, key); err != nil {
			return "", err
		}
	}
	for _, at := range *columns {
		if at >= len(header) {
			return "", &InvalidRequestError{Detail: "a file has no column " + strconv.Itoa(at) + ", counted from 0"}
		}
	}
	seen := map[string]bool{}
	for {
		record, err := r.Read()
		if errors.Is(err, io.EOF) {
			return "", nil
		}
		if err != nil {
			return "", malformed("CSV")
		}
		cells := []string{}
		for _, at := range *columns {
			cell := ""
			if at < len(record) {
				cell = record[at]
			}
			cells = append(cells, strconv.Quote(cell))
		}
		id := strings.Join(cells, ",")
		if seen[id] {
			return id, nil
		}
		seen[id] = true
	}
}

// places finds each column of a key, which is a name or a number from 0. The first column is the default.
func places(header []string, key string) ([]int, error) {
	if key == "" {
		key = "0"
	}
	var found []int
	// qsv reads a key as numbers only when each part is a number.
	numbers := strings.Trim(key, "0123456789,") == ""
	for _, part := range strings.Split(key, ",") {
		at := slices.Index(header, part)
		if numbers {
			n, err := strconv.Atoi(part)
			if err != nil {
				n = -1
			}
			at = n
		}
		if at < 0 {
			return nil, &InvalidRequestError{Detail: "the first file has no column " + strconv.Quote(part)}
		}
		found = append(found, at)
	}
	return found, nil
}
