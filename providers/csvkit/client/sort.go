package client

import (
	"bytes"
	"context"
	"encoding/csv"
	"os"
	"strconv"
	"strings"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

// Let csvsort infer ordering, then project the permutation onto the original cells.
func (r Request) sort(ctx context.Context, call provider.Call) ([]byte, *contract.Outcome) {
	data, err := os.ReadFile(r.Values["input"])
	if err != nil {
		return nil, invalid(call)
	}
	rd := csv.NewReader(bytes.NewReader(bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))))
	rd.Comma = rune(separator(r.Values["input"]))
	rd.LazyQuotes = true
	rows, err := rd.ReadAll()
	if err != nil || len(rows) == 0 {
		return nil, invalid(call)
	}
	file, err := os.CreateTemp("", "csvkit-order-*.csv")
	if err != nil {
		return nil, Runtime(call)
	}
	defer func() { _ = os.Remove(file.Name()) }()
	w := csv.NewWriter(file)
	for i, row := range rows {
		id := "row-" + strconv.Itoa(i)
		if i == 0 {
			id = "__csvkit_order__"
		}
		if err = w.Write(append(row, id)); err != nil {
			break
		}
	}
	w.Flush()
	if closeErr := file.Close(); err != nil || closeErr != nil || w.Error() != nil {
		return nil, Runtime(call)
	}
	r.Values["input"] = file.Name()
	b, problem := r.execute(ctx, call)
	if problem != nil {
		return nil, problem
	}
	ordered, err := csv.NewReader(bytes.NewReader(b)).ReadAll()
	if err != nil || len(ordered) != len(rows) {
		return nil, Runtime(call)
	}
	result := [][]string{rows[0]}
	for _, row := range ordered[1:] {
		id, ok := strings.CutPrefix(row[len(row)-1], "row-")
		n, err := strconv.Atoi(id)
		if !ok || err != nil || n < 1 || n >= len(rows) || rows[n] == nil {
			return nil, Runtime(call)
		}
		result = append(result, rows[n])
		rows[n] = nil
	}
	var out bytes.Buffer
	if csv.NewWriter(&out).WriteAll(result) != nil {
		return nil, Runtime(call)
	}
	return out.Bytes(), nil
}
