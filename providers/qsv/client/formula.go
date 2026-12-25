package client

import (
	"bufio"
	"encoding/csv"
	"errors"
	"io"
	"os"
	"regexp"
	"slices"
	"strings"
	"unicode"
)

var placeholder = regexp.MustCompile(`\{([^{}]*)\}`)

// checkTemplate refuses a name that is no column, because qsv then reads the first column and exits 0.
func (j *job) checkTemplate() error {
	if !strings.HasPrefix(j.op.Call, "apply dynfmt") && !strings.HasPrefix(j.op.Call, "apply calcconv") {
		return nil
	}
	end, err := j.exec(j.program([]string{"headers", "--just-names", "--", j.req.Args["in"]}))
	if err != nil {
		return err
	}
	var names []string
	for _, name := range lines(string(end.Stdout)) {
		names = append(names, strings.Map(func(c rune) rune {
			if unicode.IsLetter(c) || unicode.IsDigit(c) {
				return c
			}
			return '_'
		}, name))
	}
	for _, found := range placeholder.FindAllStringSubmatch(j.req.Flags["formatstr"], -1) {
		if !slices.Contains(names, found[1]) {
			return &InvalidRequestError{Detail: "no column has the name " + found[0]}
		}
	}
	return nil
}

// checkCells refuses the error texts that qsv calcconv writes in cells while it exits 0. The new column is the last one.
func (j *job) checkCells(path string) error {
	if !strings.HasPrefix(j.op.Call, "apply calcconv") {
		return nil
	}
	f, err := os.Open(path)
	if err != nil {
		return &RuntimeError{Detail: err.Error()}
	}
	defer func() { _ = f.Close() }()
	r := csv.NewReader(bufio.NewReader(f))
	r.Comma = delimiter(path)
	for {
		record, err := r.Read()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return malformed("CSV")
		}
		if last := record[len(record)-1]; strings.HasPrefix(last, "ERROR: ") {
			return &InvalidRequestError{Detail: last}
		}
	}
}
