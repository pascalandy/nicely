package client

import (
	"bufio"
	"bytes"
	"errors"
	"io/fs"
	"mime"
	"net/mail"
	"os"
	"strings"

	"github.com/pascalandy/nicely/sdk/provider"
)

func (r Request) validMailboxes(c provider.Call) bool {
	if r.backend != "mbox" {
		return true
	}
	names := []string{r.Mailbox}
	switch r.op {
	case "message copy", "message move":
		names = append(names, c.Args[4])
	case "message reply", "message forward":
		names = append(names, c.Args[2])
	case "message delete":
		names = append(names, "Trash")
	}
	for _, name := range names {
		if name == "" {
			continue
		}
		path := r.root + "/" + name
		info, err := os.Lstat(path)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil || !info.Mode().IsRegular() || !validMail(path, true) {
			return false
		}
	}
	return true
}

func validMail(path string, mbox bool) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer func() { _ = f.Close() }()
	scanner := bufio.NewScanner(f)
	scanner.Buffer(nil, 1<<20)
	var header bytes.Buffer
	readingHeader := !mbox
	first := true
	end := ""
	for scanner.Scan() {
		line := scanner.Text()
		if mbox && strings.HasPrefix(line, "From ") {
			if readingHeader || end != "" || len(strings.Fields(line)) < 3 {
				return false
			}
			first = false
			readingHeader = true
			header.Reset()
			continue
		}
		if mbox && first {
			return false
		}
		if !readingHeader {
			if end != "" && strings.TrimRight(line, " \t") == end {
				end = ""
			}
			continue
		}
		if header.Len()+len(line) > 1<<20 || strings.ContainsRune(line, 0) {
			return false
		}
		header.WriteString(line)
		header.WriteByte('\n')
		if line != "" {
			continue
		}
		msg, err := mail.ReadMessage(&header)
		if err != nil || len(msg.Header) == 0 {
			return false
		}
		if content := msg.Header.Get("Content-Type"); content != "" {
			kind, params, err := mime.ParseMediaType(content)
			if err != nil {
				return false
			}
			if strings.HasPrefix(kind, "multipart/") {
				if params["boundary"] == "" {
					return false
				}
				end = "--" + params["boundary"] + "--"
			}
		}
		readingHeader = false
	}
	return scanner.Err() == nil && !readingHeader && end == ""
}
