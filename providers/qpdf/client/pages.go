package client

import (
	"os"
	"path/filepath"
)

// Selection holds the sources of --pages. The first source is the primary
// input, as . in the topic page-selection of qpdf, unless Empty is set.
// Ranges is empty, or holds one range per source.
type Selection struct {
	Files         []string
	Ranges        []string
	Empty         bool
	PasswordFile  string
	Collate       string
	KeepFilesOpen string
	KeepThreshold string
}

// PagesSelect writes the pages of the sources to out. Without a source, it
// writes an empty file from --empty. Each source gets --file=, its range,
// and the password of PasswordFile, through the argument file of Exec.
func PagesSelect(s Selection, out string) Job {
	var a []string
	a = value(a, "--keep-files-open", s.KeepFilesOpen)
	a = value(a, "--keep-files-open-threshold", s.KeepThreshold)
	if len(s.Files) == 0 {
		return Job{Args: append(append([]string{"--empty"}, a...), out)}
	}
	primary := Input{Path: s.Files[0], PasswordFile: s.PasswordFile}
	head := primary.args()
	if s.Empty {
		head = []string{"--empty"}
	}
	a = value(a, "--collate", s.Collate)
	a = append(a, "--pages")
	for i, file := range s.Files {
		if i == 0 && !s.Empty {
			file = "."
		}
		a = append(a, "--file="+operand(file))
		if len(s.Ranges) > 0 {
			a = append(a, "--range="+s.Ranges[i])
		}
		if s.PasswordFile != "" {
			a = append(a, secret("--password=", s.PasswordFile))
		}
	}
	a = append(a, "--", out)
	return Job{Args: append(head, a...), Input: s.Files[0]}
}

// SplitJob writes the pages of in to files named after pattern, which holds
// %d, with --split-pages. size groups that many pages per file, and
// unreferenced passes --remove-unreferenced-resources. --verbose names each
// file that qpdf writes.
func SplitJob(in Input, pattern, size, unreferenced string) Job {
	split := "--split-pages"
	if size != "" {
		split += "=" + size
	}
	a := value([]string{split, "--verbose"}, "--remove-unreferenced-resources", unreferenced)
	return job(in, append(a, pattern)...)
}

// SplitFiles returns each file that a split wrote into folder, from the
// lines of --verbose. It reports false when those lines and the files of
// folder differ, so a drifted line never loses a page.
func SplitFiles(r Reply, folder string) ([]string, bool) {
	files := parseWrote(r.Stdout)
	entries, err := os.ReadDir(folder)
	if err != nil || len(entries) != len(files) {
		return nil, false
	}
	for _, file := range files {
		if _, err := os.Stat(file); err != nil || filepath.Dir(file) != folder {
			return nil, false
		}
	}
	return files, true
}

// RotateJob writes in to out with --rotate=angle[:range], and with
// --flatten-rotation when flatten is set. An empty angle rotates nothing.
func RotateJob(in Input, out, angle, pages string, flatten bool) Job {
	var a []string
	if angle != "" {
		rotate := "--rotate=" + angle
		if pages != "" {
			rotate += ":" + pages
		}
		a = append(a, rotate)
	}
	a = when(a, "--flatten-rotation", flatten)
	return job(in, append(a, out)...)
}

// Layer holds the options of --overlay, or of --underlay when Under is set.
type Layer struct {
	Under            bool
	File             string
	PasswordFile     string
	To, From, Repeat string
}

// LayerJob writes in to out with the layer.
func LayerJob(in Input, out string, l Layer) Job {
	mode := "--overlay"
	if l.Under {
		mode = "--underlay"
	}
	a := []string{mode, "--file=" + operand(l.File)}
	if l.PasswordFile != "" {
		a = append(a, secret("--password=", l.PasswordFile))
	}
	a = value(a, "--to", l.To)
	a = value(a, "--from", l.From)
	a = value(a, "--repeat", l.Repeat)
	return job(in, append(append(a, "--"), out)...)
}
