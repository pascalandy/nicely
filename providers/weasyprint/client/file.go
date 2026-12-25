package client

import (
	"bytes"
	"compress/zlib"
	"io"
	"regexp"
	"strconv"
	"strings"
)

// pdfFile holds the objects of a PDF file by number.
type pdfFile struct {
	version string
	root    int
	objects map[int]object
}

// object is one object. text is its source with each nonempty string as (x), so the words of a page never look like PDF.
// data holds the bytes of a stream, and is nil for another object.
type object struct {
	text string
	data []byte
}

// place says where the cross-reference puts an object: at an offset, or at an index of an object stream.
type place struct{ offset, stream, index int }

var (
	fileStart  = regexp.MustCompile(`^%PDF-([0-9]\.[0-9])\n%\x{1F5A4}\n`)
	fileEnd    = regexp.MustCompile(`\nstartxref\n([0-9]+)\n%%EOF\n$`)
	tableStart = regexp.MustCompile(`^xref\n0 ([0-9]+)\n`)
	tableRow   = regexp.MustCompile(`^([0-9]{10}) ([0-9]{5}) ([nf]) \n$`)
	trailer    = regexp.MustCompile(`^trailer\n<<\n/Size ([0-9]+)\n/Root ([0-9]+) 0 R\n(?:/Info [0-9]+ 0 R\n)?(?:/ID \[[^\n]*\]\n)?>>\n$`)
	streamXRef = regexp.MustCompile(`^<</Type /XRef/Index \[0 ([0-9]+)\]/W \[1 ([1-8]) ([1-8])\]/Size ([0-9]+)/Root ([0-9]+) 0 R(?:/Info ([0-9]+) 0 R)?(?:/ID \[\(x\) \(x\)\])?/Filter /FlateDecode/Length [0-9]+>>$`)
	streamOf   = regexp.MustCompile(`^<</Type /ObjStm/N ([0-9]+)/First ([0-9]+)`)
	lengthEnd  = regexp.MustCompile(`/Length ([0-9]+)>>$`)
)

const (
	rowSize   = 20
	flate     = "/Filter /FlateDecode/Length "
	objectEnd = "\nendobj\n"
	streamEnd = "\nendstream"
)

// parseFile reads each object at its place. The objects must fill the file from the header to the cross-reference.
func parseFile(raw []byte) (pdfFile, error) {
	f := pdfFile{objects: map[int]object{}}
	head := fileStart.FindSubmatch(raw)
	// The end is short, so the pattern does not walk over the whole file.
	tail := fileEnd.FindSubmatch(raw[max(0, len(raw)-40):])
	if head == nil || tail == nil {
		return f, errPDF
	}
	f.version = string(head[1])
	start, stop := number(string(tail[1])), len(raw)-len(tail[0])+1
	if start < len(head[0]) || start >= stop {
		return f, errPDF
	}
	places, end, err := f.crossReference(raw[:stop], start)
	if err != nil {
		return f, err
	}
	byOffset, count := map[int]int{}, 0
	for n, p := range places {
		if p.offset > 0 {
			byOffset[p.offset] = n
			count++
		}
	}
	if len(byOffset) != count {
		return f, errPDF
	}
	for at := len(head[0]); at < end; count-- {
		n, found := byOffset[at]
		if !found {
			return f, errPDF
		}
		next := end
		for i := at; i < end; {
			// A string of the page can hold the end mark, so an object of the table must follow it.
			j := bytes.Index(raw[i:end], []byte(objectEnd))
			if j < 0 {
				return f, errPDF
			}
			i += j + len(objectEnd)
			if _, follows := byOffset[i]; follows || i == end {
				next = i
				break
			}
		}
		o, err := readObject(raw[at:next], n)
		if err != nil {
			return f, err
		}
		f.objects[n], at = o, next
	}
	if count != 0 {
		return f, errPDF
	}
	return f, f.unpack(places)
}

// crossReference returns the place of each object, and the offset where the objects end.
func (f *pdfFile) crossReference(raw []byte, start int) (map[int]place, int, error) {
	places := map[int]place{}
	table := tableStart.FindSubmatch(raw[start:])
	if table == nil {
		return places, len(raw), f.streamPlaces(raw[start:], start, places)
	}
	size, rows := number(string(table[1])), raw[start+len(table[0]):]
	if size < 2 || size > len(rows)/rowSize {
		return nil, 0, errPDF
	}
	for n := range size {
		row := tableRow.FindSubmatch(rows[n*rowSize : (n+1)*rowSize])
		if row == nil || (n == 0) != (row[3][0] == 'f') {
			return nil, 0, errPDF
		}
		if n > 0 {
			places[n] = place{offset: number(string(bytes.TrimLeft(row[1], "0")))}
		}
	}
	end := trailer.FindSubmatch(rows[size*rowSize:])
	if end == nil || number(string(end[1])) != size {
		return nil, 0, errPDF
	}
	f.root = number(string(end[2]))
	return places, start, nil
}

func (f *pdfFile) streamPlaces(raw []byte, start int, places map[int]place) error {
	name, _, _ := bytes.Cut(raw, []byte(" "))
	self := number(string(name))
	o, err := readObject(raw, self)
	if err != nil {
		return err
	}
	head := streamXRef.FindStringSubmatch(o.text)
	rows, err := o.content()
	if head == nil || err != nil {
		return errPDF
	}
	size, second, third := number(head[1]), number(head[2]), number(head[3])
	width := 1 + second + third
	if head[1] != head[4] || size != self+1 || len(rows) != size*width {
		return errPDF
	}
	f.root = number(head[5])
	for n := 1; n < size; n++ {
		row := rows[n*width : (n+1)*width]
		a, b := bigEndian(row[1:1+second]), bigEndian(row[1+second:])
		switch {
		case row[0] == 1 && a > 0 && b == 0:
			places[n] = place{offset: a}
		case row[0] == 2 && a > 0:
			places[n] = place{stream: a, index: b}
		default:
			return errPDF
		}
	}
	if _, found := places[number(head[6])]; places[self].offset != start || head[6] != "" && !found {
		return errPDF
	}
	return nil
}

// unpack reads the objects of the object streams.
func (f *pdfFile) unpack(places map[int]place) error {
	packed := map[int][]object{}
	numbers := map[int][]int{}
	for n, p := range places {
		if p.stream == 0 {
			continue
		}
		if _, done := packed[p.stream]; !done {
			var err error
			if numbers[p.stream], packed[p.stream], err = f.objects[p.stream].unpack(); err != nil {
				return err
			}
		}
		if p.index < 0 || p.index >= len(packed[p.stream]) || numbers[p.stream][p.index] != n {
			return errPDF
		}
		f.objects[n] = packed[p.stream][p.index]
	}
	return nil
}

func (o object) unpack() ([]int, []object, error) {
	head := streamOf.FindStringSubmatch(o.text)
	content, err := o.content()
	if head == nil || err != nil {
		return nil, nil, errPDF
	}
	count, first := number(head[1]), number(head[2])
	if first < 1 || first > len(content) {
		return nil, nil, errPDF
	}
	index := strings.Fields(string(content[:first]))
	if len(index) != 2*count {
		return nil, nil, errPDF
	}
	body := content[first:]
	numbers, objects := make([]int, count), make([]object, count)
	for i := range count {
		start, stop := number(index[2*i+1]), len(body)
		if i+1 < count {
			stop = number(index[2*i+3]) - 1
		}
		if start < 0 || stop < start || stop > len(body) {
			return nil, nil, errPDF
		}
		text, rest, err := bare(body[start:stop])
		if err != nil || rest != nil {
			return nil, nil, errPDF
		}
		numbers[i], objects[i] = number(index[2*i]), object{text: text}
	}
	return numbers, objects, nil
}

// readObject reads one object that fills chunk, and inflates its stream whole.
func readObject(chunk []byte, n int) (object, error) {
	body, found := bytes.CutPrefix(chunk, []byte(strconv.Itoa(n)+" 0 obj\n"))
	body, ends := bytes.CutSuffix(body, []byte(objectEnd))
	if !found || !ends {
		return object{}, errPDF
	}
	text, rest, err := bare(body)
	if err != nil || rest == nil {
		return object{text: text}, err
	}
	data, ends := bytes.CutSuffix(rest, []byte(streamEnd))
	length := lengthEnd.FindStringSubmatch(text)
	if !ends || length == nil || number(length[1]) != len(data) {
		return object{}, errPDF
	}
	o := object{text, data}
	return o, o.inflate(io.Discard)
}

// bare returns the source of an object with each nonempty string as (x), and the bytes after the mark of a stream.
func bare(body []byte) (string, []byte, error) {
	mark := []byte("\nstream\n")
	var text strings.Builder
	depth, length := 0, 0
	for i := 0; i < len(body); i++ {
		c := body[i]
		switch {
		case depth == 0 && c == '\n' && bytes.HasPrefix(body[i:], mark):
			return text.String(), body[i+len(mark):], nil
		case depth == 0 && c != '(':
			text.WriteByte(c)
		case c == '(':
			if depth == 0 {
				length = -1
			}
			depth++
			length++
		case c == ')':
			depth--
			if depth == 0 {
				text.WriteString("(" + strings.Repeat("x", min(length, 1)) + ")")
			}
			length++
		default:
			if c == '\\' {
				i++
			}
			length++
		}
	}
	if depth != 0 {
		return "", nil, errPDF
	}
	return text.String(), nil, nil
}

func (o object) inflate(to io.Writer) error {
	source := bytes.NewReader(o.data)
	if !strings.Contains(o.text, flate) {
		_, err := io.Copy(to, source)
		return err
	}
	inflated, err := zlib.NewReader(source)
	if err != nil {
		return err
	}
	// The zlib reader checks the sum at the end, and leaves other bytes unread.
	if _, err := io.Copy(to, inflated); err != nil || source.Len() != 0 {
		return errPDF
	}
	return nil
}

func (o object) content() ([]byte, error) {
	if o.data == nil {
		return nil, errPDF
	}
	var out bytes.Buffer
	err := o.inflate(&out)
	return out.Bytes(), err
}

func bigEndian(raw []byte) int {
	n := 0
	for _, b := range raw {
		n = n<<8 | int(b)
	}
	return n
}
