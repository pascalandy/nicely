package client

import (
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/pascalandy/nicely/sdk/contract"
)

var (
	chapter = regexp.MustCompile(`(?m)^[0-9]+:[0-9]{2}:[0-9]{2}\.[0-9]{3} `)
	field   = regexp.MustCompile(`(?m)^([a-zA-Z0-9-]+) +: (.+)$`)
)

func (r request) inspect(book string) (Result, map[string]string, *contract.Outcome) {
	text, problem := r.exec("m4b-tool", "meta", book)
	if problem != nil {
		return Result{}, nil, problem
	}
	fields := map[string]string{}
	for _, match := range field.FindAllStringSubmatch(text, -1) {
		fields[match[1]] = match[2]
	}
	if len(fields) == 0 || !strings.Contains(text, "Empty tag fields") {
		return Result{}, nil, r.failed()
	}
	return Result{Text: strings.TrimSpace(text), Count: len(chapter.FindAllString(text, -1))}, fields, nil
}

func (r request) merge(out string) *contract.Outcome {
	a := r.call.Args
	args := []string{"merge", "--output-file=" + out}
	tracks := a[1:]
	if r.job == "merge-tags" {
		cover := filepath.Join(r.dir, "image.jpg")
		if copyFile(a[3], cover) != nil {
			return r.invalid()
		}
		args = append(args, "--name="+a[1], "--artist="+a[2], "--cover="+cover)
		tracks = a[4:]
	}
	if r.job == "merge-filenames" {
		args = append(args, "--use-filenames-as-chapters", "--chapter-algo=none", "--no-chapter-reindexing")
	}
	for _, src := range tracks {
		dir, err := os.MkdirTemp(r.dir, "track-")
		if err != nil {
			return r.failed()
		}
		path := filepath.Join(dir, filepath.Base(src))
		if copyFile(src, path) != nil {
			return r.invalid()
		}
		args = append(args, path)
	}
	_, problem := r.exec("m4b-tool", args...)
	return problem
}

func (r request) execute() (Result, *contract.Outcome) {
	a := r.call.Args
	book := filepath.Join(r.dir, "book.m4b")
	out := filepath.Join(r.dir, "result.m4b")
	if strings.HasPrefix(r.job, "merge") {
		if problem := r.merge(out); problem != nil {
			return Result{}, problem
		}
	} else {
		src := a[0]
		if r.job != "meta" {
			src = a[1]
		}
		if copyFile(src, book) != nil {
			return Result{}, r.invalid()
		}
		switch r.job {
		case "meta":
			res, _, problem := r.inspect(book)
			return res, problem
		case "split", "split-fixed":
			return r.split(book)
		case "export-cover", "export-chapters":
			return r.export(book)
		case "chapters":
			if _, problem := r.exec("m4b-tool", "chapters", "--adjust-by-silence", "--output-file="+out, book); problem != nil {
				return Result{}, problem
			}
			// The adjusted marks are on the working input. The output flag saves the original.
			out = book
		default:
			out = book
			if problem := r.edit(book); problem != nil {
				return Result{}, problem
			}
		}
	}
	duration, problem := r.decode(out, false)
	if problem != nil {
		return Result{}, problem
	}
	if math.Abs(duration-r.duration) > 0.15*float64(len(a)) {
		return Result{}, r.failed()
	}
	res, fields, problem := r.inspect(out)
	if problem != nil {
		return Result{}, problem
	}
	var lines []string
	for line := range strings.SplitSeq(res.Text, "\n") {
		if mark.MatchString(line) {
			lines = append(lines, line)
		}
	}
	switch r.job {
	case "merge-filenames":
		if len(lines) != len(a)-1 {
			return Result{}, r.failed()
		}
		for i, path := range a[1:] {
			if mark.FindStringSubmatch(lines[i])[5] != strings.TrimSuffix(filepath.Base(path), filepath.Ext(path)) {
				return Result{}, r.failed()
			}
		}
	case "chapters":
		if len(lines) == 0 {
			return Result{}, r.failed()
		}
	case "merge-tags":
		if fields["name"] != a[1] || fields["artist"] != a[2] || fields["cover"] == "" {
			return Result{}, r.failed()
		}
	case "tag":
		if fields["name"] != a[2] || fields["artist"] != a[3] {
			return Result{}, r.failed()
		}
	case "import-chapters":
		if !slices.Equal(lines, r.lines) {
			return Result{}, r.failed()
		}
	case "remove":
		for _, key := range strings.Split(a[2], ",") {
			if fields[key] != "" {
				return Result{}, r.failed()
			}
		}
	default:
		if res.Count == 0 {
			return Result{}, r.failed()
		}
	}
	result, problem := r.publish(out)
	result.Count = res.Count
	result.Metadata = map[string]string{"chapter_marks": strings.Join(lines, "\n"), "title": fields["name"], "artist": fields["artist"], "cover": fields["cover"]}
	if len(lines) > 1 {
		result.SecondMS = milliseconds(mark.FindStringSubmatch(lines[1]))
	}
	return result, problem
}

func (r request) edit(book string) *contract.Outcome {
	a := r.call.Args
	args := []string{"meta", book}
	switch r.job {
	case "tag":
		args = append(args, "--name="+a[2], "--artist="+a[3])
	case "remove":
		args = append(args, "--remove="+a[2])
	case "import-chapters":
		marks := filepath.Join(r.dir, "book.chapters.txt")
		if copyFile(a[2], marks) != nil {
			return r.invalid()
		}
		args = append(args, "--import-chapters="+filepath.Base(marks))
	}
	_, problem := r.exec("m4b-tool", args...)
	return problem
}

func (r request) export(book string) (Result, *contract.Outcome) {
	name := "marks.txt"
	if r.job == "export-cover" {
		name = "image.jpg"
	}
	dst := filepath.Join(r.dir, name)
	if _, problem := r.exec("m4b-tool", "meta", "--"+r.job+"="+name, book); problem != nil {
		return Result{}, problem
	}
	if r.job == "export-cover" {
		if _, err := os.Stat(dst); os.IsNotExist(err) {
			// 0.5.2 sometimes lists the art but exits successfully without extracting it.
			if _, problem := r.exec("mp4art", "--extract", book); problem != nil {
				return Result{}, problem
			}
			dst = filepath.Join(r.dir, "book.art[0].jpg")
			if _, err = os.Stat(dst); os.IsNotExist(err) {
				dst = filepath.Join(r.dir, "book.art[0].png")
			}
		}
	} else {
		if len(marks(dst, r.duration)) == 0 {
			return Result{}, r.failed()
		}
	}
	if r.job == "export-cover" && !validCover(dst) {
		return Result{}, r.failed()
	}
	return r.publish(dst)
}
