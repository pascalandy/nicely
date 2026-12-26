package client

import (
	"encoding/csv"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// errorLimit bounds the errors that one answer lists.
const errorLimit = 100

// hashes pairs each hash with the input that the caller named. qsv answers in the order of the inputs.
func (j *job) hashes(path string) (facts, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, &RuntimeError{Detail: err.Error()}
	}
	found := lines(string(data))
	if len(found) != len(j.req.Inputs) {
		return nil, malformed("hashes")
	}
	list := []facts{}
	bits := 0
	for i, line := range found {
		sum, _, _ := strings.Cut(line, " ")
		if sum == "" || strings.Trim(sum, "0123456789abcdef") != "" {
			return nil, malformed("hashes")
		}
		bits = 4 * len(sum)
		list = append(list, facts{"path": j.req.Inputs[i], "blake3": sum})
	}
	return facts{"hashes": list, "count": len(list), "bits": bits}, nil
}

func (j *job) hashCheck() (Result, error) {
	end, err := j.start(1)
	if err != nil {
		return Result{}, err
	}
	good, bad := 0, []string{}
	for _, line := range lines(string(end.Stdout)) {
		name, state, _ := strings.Cut(line, ": ")
		switch {
		case state == "OK":
			good++
		case strings.HasPrefix(state, "FAILED"):
			bad = append(bad, name)
		default:
			return Result{}, malformed("check")
		}
	}
	if good+len(bad) == 0 || (len(bad) == 0) != (end.Exit == 0) {
		return Result{}, mapFailure(max(end.Exit, 1), j.clean(string(end.Stderr)))
	}
	return Result{Data: facts{"passed": len(bad) == 0, "matched": good, "failed": bad, "failed_count": len(bad)}, Text: string(end.Stdout)}, nil
}

func (j *job) wellFormed() (Result, error) {
	end, err := j.start(1)
	if err != nil {
		return Result{}, err
	}
	var answer struct {
		Records int      `json:"num_records"`
		Fields  []string `json:"fields"`
		Errors  []struct {
			Detail string `json:"detail"`
		} `json:"errors"`
	}
	report := end.Stdout
	if len(report) == 0 {
		// qsv writes the report of a bad file on stderr.
		report = end.Stderr
	}
	if err := decodeJSON(report, &answer); err != nil {
		return Result{}, mapFailure(max(end.Exit, 1), j.clean(string(end.Stderr)))
	}
	if (len(answer.Errors) == 0) != (end.Exit == 0) {
		return Result{}, malformed("check")
	}
	if len(answer.Errors) > 0 {
		problem := j.clean(answer.Errors[0].Detail)
		return Result{Data: facts{"passed": false, "problem": problem}, Text: problem + "\n"}, nil
	}
	in := j.req.Args["in"]
	if open, err := openQuote(in, delimiter(in)); err != nil || open {
		return Result{Data: facts{"passed": false, "problem": cutQuote}, Text: cutQuote + "\n"}, err
	}
	return Result{Data: facts{"passed": true, "count": answer.Records, "columns": answer.Fields}}, nil
}

func (j *job) schemaCheck() (Result, error) {
	end, err := j.start(1)
	if err != nil {
		return Result{}, err
	}
	if end.Exit == 0 {
		return Result{Data: facts{"passed": true}}, nil
	}
	problem := detail(j.clean(string(end.Stderr)), "")
	var remote *NetworkRefusedError
	if errors.As(mapFailure(1, problem), &remote) {
		return Result{}, remote
	}
	if problem == "" {
		return Result{}, malformed("check")
	}
	return Result{Data: facts{"passed": false, "problem": problem}, Text: problem + "\n"}, nil
}

// invalidRows is the last line that qsv validate writes when a row breaks the schema (sources/qsv-runs.txt).
var invalidRows = regexp.MustCompile(`(?m)^([0-9,]+) out of ([0-9,]+) records invalid`)

// check runs the schema on each row, and leaves the files of qsv beside the private copy.
func (j *job) checkRows() (facts, error) {
	end, err := j.start(1)
	if err != nil {
		return nil, err
	}
	if end.Exit == 0 {
		count, err := j.exec(j.program([]string{"count", "--", j.req.Args["in"]}))
		if err != nil {
			return nil, err
		}
		rows, err := strconv.Atoi(strings.TrimSpace(string(count.Stdout)))
		if err != nil {
			return nil, malformed("count")
		}
		return facts{"passed": true, "count": rows, "invalid_count": 0, "problems": []facts{}}, nil
	}
	report := j.req.Args["in"] + ".validation-errors.tsv"
	f, err := os.Open(report)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, mapFailure(1, j.clean(string(end.Stderr)))
	}
	if err != nil {
		return nil, &RuntimeError{Detail: err.Error()}
	}
	defer func() { _ = f.Close() }()
	r := csv.NewReader(f)
	r.Comma, r.LazyQuotes, r.FieldsPerRecord = '\t', true, -1
	records, err := r.ReadAll()
	if err != nil || len(records) < 2 {
		return nil, malformed("error report")
	}
	problems, rows := []facts{}, map[string]bool{}
	for _, record := range records[1:] {
		if len(record) != 3 {
			return nil, malformed("error report")
		}
		rows[record[0]] = true
		row, err := strconv.Atoi(record[0])
		if err != nil {
			return nil, malformed("error report")
		}
		if len(problems) < errorLimit {
			problems = append(problems, facts{"row": row, "column": record[1], "message": record[2]})
		}
	}
	found := facts{"passed": false, "invalid_count": len(rows), "problem_count": len(records) - 1, "problems": problems}
	if m := invalidRows.FindSubmatch(end.Stderr); m != nil {
		if n, err := strconv.Atoi(strings.ReplaceAll(string(m[2]), ",", "")); err == nil {
			found["count"] = n
		}
	}
	return found, nil
}

func (j *job) validate() (Result, error) {
	found, err := j.checkRows()
	if err != nil {
		return Result{}, err
	}
	var b strings.Builder
	problems, _ := found["problems"].([]facts)
	for _, p := range problems {
		line, err := json.Marshal(p)
		if err != nil {
			return Result{}, &RuntimeError{Detail: err.Error()}
		}
		b.Write(append(line, '\n'))
	}
	return Result{Data: found, Text: b.String()}, nil
}

// splitValid gives the three files of qsv validate plain names. A file whose rows are all valid gives no file.
func (j *job) splitValid(res *Result) ([]output, error) {
	found, err := j.checkRows()
	if err != nil {
		return nil, err
	}
	delete(found, "problems")
	for name, value := range found {
		res.Data[name] = value
	}
	in := j.req.Args["in"]
	base := filepath.Base(in)
	stem := strings.TrimSuffix(base, filepath.Ext(base))
	var files []output
	for _, f := range [][2]string{{".valid", ".valid" + filepath.Ext(base)}, {".invalid", ".invalid" + filepath.Ext(base)}, {".validation-errors.tsv", ".errors.tsv"}} {
		if info, err := os.Stat(in + f[0]); err == nil && info.Size() > 0 {
			files = append(files, output{in + f[0], stem + f[1]})
		}
	}
	if found["passed"] == false && len(files) < 2 {
		return nil, malformed("split")
	}
	return files, nil
}
