package client

import (
	"regexp"
	"strconv"
	"strings"
)

// Encryption is what --show-encryption prints, as the experiments on
// enc.pdf and plain.pdf show.
type Encryption struct {
	Encrypted    bool              `json:"encrypted"`
	R            int               `json:"r,omitempty"`
	P            int               `json:"p,omitempty"`
	UserPassword *string           `json:"user_password,omitempty"`
	Key          string            `json:"encryption_key,omitempty"`
	Supplied     string            `json:"supplied_password"`
	Permissions  map[string]bool   `json:"permissions,omitempty"`
	Methods      map[string]string `json:"methods,omitempty"`
}

var (
	encryptionValue = regexp.MustCompile(`^(R|P|User password|Encryption key) = ?(.*)$`)
	encryptionColon = regexp.MustCompile(`^([a-z ]+): (.+)$`)
)

func parseEncryption(stdout []byte) (Encryption, bool) {
	e := Encryption{Encrypted: true, Supplied: "none", Permissions: map[string]bool{}, Methods: map[string]string{}}
	for _, line := range lines(stdout) {
		switch {
		case line == "File is not encrypted":
			return Encryption{Supplied: "none"}, true
		case line == "Supplied password is owner password":
			e.Supplied = "owner"
		case line == "Supplied password is user password" && e.Supplied != "owner":
			e.Supplied = "user"
		case line == "Supplied password is user password":
		case line == "Incorrect password supplied":
			e.Supplied = "incorrect"
		case encryptionValue.MatchString(line):
			if !e.value(encryptionValue.FindStringSubmatch(line)) {
				return Encryption{}, false
			}
		case encryptionColon.MatchString(line):
			m := encryptionColon.FindStringSubmatch(line)
			name := strings.ReplaceAll(m[1], " ", "_")
			switch {
			case strings.HasSuffix(m[1], " method"):
				e.Methods[strings.TrimSuffix(name, "_method")] = m[2]
			case m[2] == "allowed" || m[2] == "not allowed":
				e.Permissions[name] = m[2] == "allowed"
			default:
				return Encryption{}, false
			}
		default:
			return Encryption{}, false
		}
	}
	return e, e.R > 0
}

// value keeps one name = value line, and reports whether it parsed.
func (e *Encryption) value(m []string) bool {
	switch m[1] {
	case "R", "P":
		n, err := strconv.Atoi(m[2])
		if err != nil {
			return false
		}
		if m[1] == "R" {
			e.R = n
		} else {
			e.P = n
		}
	case "User password":
		password := m[2]
		e.UserPassword = &password
	default:
		e.Key = m[2]
	}
	return true
}

// Attachment is one embedded file that --list-attachments prints. The
// details come from --verbose, from its first data stream.
type Attachment struct {
	Key         string `json:"key"`
	Object      string `json:"object"`
	Description string `json:"description,omitempty"`
	Filename    string `json:"filename,omitempty"`
	MimeType    string `json:"mime_type,omitempty"`
	Created     string `json:"created,omitempty"`
	Modified    string `json:"modified,omitempty"`
	Checksum    string `json:"checksum,omitempty"`
}

var (
	attachmentLine = regexp.MustCompile(`^(\S.*) -> (\d+,\d+)$`)
	detailLine     = regexp.MustCompile(`^ {2,6}(description|preferred name|creation date|modification date|mime type|checksum): (.*)$`)
	// listLine is a line of all names or all data streams, which list each
	// name and stream that the first data stream already gives.
	listLine = regexp.MustCompile(`^(  all (names|data streams):|    /\S+ -> .*)$`)
)

func parseAttachments(stdout []byte) ([]Attachment, bool) {
	list := []Attachment{}
	for _, line := range lines(stdout) {
		if strings.HasSuffix(line, " has no embedded files") {
			return list, true
		}
		if m := attachmentLine.FindStringSubmatch(line); m != nil {
			list = append(list, Attachment{Key: m[1], Object: m[2]})
			continue
		}
		if len(list) == 0 || !strings.HasPrefix(line, "  ") {
			return nil, false
		}
		m := detailLine.FindStringSubmatch(line)
		switch {
		case m != nil:
			list[len(list)-1].detail(m[1], m[2])
		case !listLine.MatchString(line):
			return nil, false
		}
	}
	return list, true
}

// detail keeps one detail line, and only the first data stream of each.
func (a *Attachment) detail(name, v string) {
	switch name {
	case "description":
		a.Description = v
	case "preferred name":
		a.Filename = v
	default:
		a.stream(name, v)
	}
}

// stream keeps a detail of a data stream when no earlier stream gave it.
func (a *Attachment) stream(name, v string) {
	switch name {
	case "creation date":
		if a.Created == "" {
			a.Created = v
		}
	case "modification date":
		if a.Modified == "" {
			a.Modified = v
		}
	case "mime type":
		if a.MimeType == "" {
			a.MimeType = v
		}
	default:
		if a.Checksum == "" {
			a.Checksum = v
		}
	}
}

// LinearizationReport is what --check-linearization prints.
type LinearizationReport struct {
	Linearized bool     `json:"linearized"`
	Valid      bool     `json:"valid"`
	Problems   []string `json:"problems"`
}

func parseLinearization(stdout []byte, warnings []string) (LinearizationReport, bool) {
	r := LinearizationReport{Problems: append([]string{}, warnings...)}
	for _, line := range lines(stdout) {
		switch {
		case strings.HasSuffix(line, " is not linearized"):
			return r, true
		case strings.HasSuffix(line, ": no linearization errors"):
			r.Linearized, r.Valid = true, len(warnings) == 0
		}
	}
	if len(warnings) > 0 {
		r.Linearized = true
	}
	return r, r.Linearized
}
