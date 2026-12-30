package client

import (
	"bytes"
	"fmt"
	"regexp"
	"strconv"

	"github.com/pascalandy/nicely/sdk/pdf"
)

var (
	encrypted = regexp.MustCompile(`/Encrypt(?:[^A-Za-z]|$)`)
	qtTable   = regexp.MustCompile(`^xref\n0 ([0-9]+)\n`)
	qtEntry   = regexp.MustCompile(`^[0-9]{10} [0-9]{5} [nf] \n$`)
	qtArray   = regexp.MustCompile(`^([0-9]+ 0 obj)\[((?: [0-9]+ 0 R)+)\]\s*endobj\s*$`)
	qtKids    = regexp.MustCompile(`/Kids ([0-9]+) 0 R`)
)

// Qt writes indirect Kids arrays and joins obj to the opening bracket.
// Expand those arrays only in a verification copy. Use the original xref
// to locate every object before adjusting offsets for the expanded bytes.
func validPDF(data []byte) bool {
	if encrypted.Match(data) {
		return false
	}
	if pdf.Verify(data) == nil {
		return true
	}
	sx := bytes.LastIndex(data, []byte("startxref"))
	if sx < 0 {
		return false
	}
	fields := bytes.Fields(data[sx:])
	if len(fields) != 3 || string(fields[2]) != "%%EOF" {
		return false
	}
	x, err := strconv.Atoi(string(fields[1]))
	if err != nil || x <= 0 || x >= sx {
		return false
	}
	header := qtTable.FindSubmatch(data[x:sx])
	if header == nil {
		return false
	}
	count, err := strconv.Atoi(string(header[1]))
	start := x + len(header[0])
	if err != nil || count < 2 || count > (sx-start)/20 {
		return false
	}
	table := bytes.Clone(data[start : start+20*count])
	offsets := make([]int, count+1)
	offsets[count] = x
	next := x
	arrays := map[string][]byte{}
	for i := count - 1; i >= 0; i-- {
		row := table[i*20 : (i+1)*20]
		if !qtEntry.Match(row) {
			return false
		}
		if row[17] == 'f' {
			offsets[i] = next
			continue
		}
		off, _ := strconv.Atoi(string(row[:10]))
		if i == 0 || off <= 0 || off >= next || !bytes.HasPrefix(data[off:next], fmt.Appendf(nil, "%d 0 obj", i)) || string(row[11:16]) != "00000" {
			return false
		}
		if m := qtArray.FindSubmatch(data[off:next]); m != nil {
			arrays[strconv.Itoa(i)] = m[2]
		}
		offsets[i], next = off, off
	}
	if len(arrays) == 0 {
		return false
	}
	var check bytes.Buffer
	check.Write(data[:next])
	for i := 1; i < count; i++ {
		row := table[20*i:]
		if row[17] == 'f' {
			continue
		}
		obj := data[offsets[i]:offsets[i+1]]
		copy(row, fmt.Appendf(nil, "%010d", check.Len()))
		if arrays[strconv.Itoa(i)] != nil {
			obj = bytes.Replace(obj, []byte("obj["), []byte("obj ["), 1)
		} else if bytes.Contains(obj, []byte("/Type/Pages")) && !bytes.Contains(obj, []byte("stream")) {
			m := qtKids.FindSubmatch(obj)
			if m != nil {
				kids := arrays[string(m[1])]
				if kids == nil {
					return false
				}
				obj = bytes.Replace(obj, m[0], fmt.Appendf(nil, "/Kids[%s]", kids), 1)
			}
		}
		check.Write(obj)
		if check.Len() > maxBook {
			return false
		}
	}
	pos := check.Len()
	check.Write(header[0])
	check.Write(table)
	check.Write(data[start+len(table) : sx])
	fmt.Fprintf(&check, "startxref\n%d\n%%%%EOF\n", pos)
	return pdf.Verify(check.Bytes()) == nil
}
