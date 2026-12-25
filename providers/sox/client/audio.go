package client

import (
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/wrap"
)

// Sound describes the audio of one file after a whole decoding.
type Sound struct {
	Format, Encoding         string
	Rate                     float64
	Channels, Bits           int
	Samples                  int64
	Peak, RMS                float64
	Comments                 []string
	LengthVerified, Damaged  bool
	Bytes                    int64
	fingerprint, commentText string
}

// Seconds gives the duration of the audio.
func (a Sound) Seconds() float64 { return Round(float64(a.Samples) / a.Rate) }

// source is one input file, as the call names it.
type source struct {
	path   string
	format format
	layout layout
	// before holds the options that sox takes before the file, such as its volume.
	before []string
	// lenient keeps the audio that sox can read from a damaged file. ignoreLength reads past the length in the header.
	lenient, ignoreLength bool
}

func (in source) args(name string) []string {
	args := append(slices.Clone(in.before), in.layout.args()...)
	if in.ignoreLength {
		args = append(args, "--ignore-length")
	}
	return append(args, "-t", in.format.name, name)
}

// loaded is one input under its private name.
type loaded struct {
	source
	Sound
	name     string
	warnings []string
}

// checkInput refuses a path that is no readable regular file.
func checkInput(path string) error {
	if err := platform.CheckRegularInput(path); err != nil {
		return invalid("input", "%s", err)
	}
	return nil
}

func (s *session) load(in source) (loaded, error) {
	name, err := s.link(in.path, "."+in.format.name)
	if err != nil {
		return loaded{}, err
	}
	l := loaded{source: in, name: name}
	l.Sound, l.warnings, err = s.decode(in, name)
	if err == nil && l.Damaged {
		err = s.mend(&l)
	}
	return l, err
}

// mend saves what sox could read, because effects such as pad trust the length in the damaged header.
func (s *session) mend(l *loaded) error {
	in, whole := l.source, s.path(".wav")
	in.before = nil
	rep, err := s.sox(slices.Concat([]string{"-D"}, in.args(l.name), []string{"-t", "wav", whole})...)
	if err != nil {
		return err
	}
	if rep.exit != 0 {
		return drift("a damaged file")
	}
	l.format, _ = pickFormat("", "wav")
	l.name, l.layout, l.ignoreLength = whole, layout{}, false
	return nil
}

// decode reads one file whole. sox exits 0 for most cut files, so the messages, the header, and the frames all have a say.
func (s *session) decode(in source, name string) (Sound, []string, error) {
	in.before = nil
	m := newMeter()
	p := s.program(slices.Concat([]string{"-R", "-D", "--temp", s.dir}, in.args(name), []string{"-t", "s32", "--endian", "little", "-"}))
	p.Stdout = m
	ended, err := s.exec(p)
	if err != nil {
		return Sound{}, nil, err
	}
	r := s.report(ended)
	bad := func(detail string) error { return &AudioError{in.path, detail, m.count == 0} }
	if r.exit != 0 || m.count == 0 && len(r.fails) > 0 {
		detail := "sox cannot read it"
		if len(r.fails) > 0 {
			detail = r.fails[0].text
		}
		return Sound{}, nil, bad(detail)
	}
	a := Sound{Format: in.format.name, Peak: Round(m.peak), RMS: Round(m.rms()), fingerprint: m.sum()}
	declared, err := s.header(in, name, &a)
	if err != nil {
		return Sound{}, nil, err
	}
	a.Samples = m.count / int64(a.Channels)
	info, err := os.Stat(name)
	if err != nil {
		return Sound{}, nil, err
	}
	a.Bytes = info.Size()
	container, err := checkContainer(name, in.format.name)
	if err != nil {
		return Sound{}, nil, err
	}
	if in.format.name == "wv" {
		if total, ok := wavpackSamples(name); ok {
			declared = total
		}
	}
	if strings.HasPrefix(in.format.name, "aif") {
		if total, ok := aiffSamples(name); ok {
			declared = total
		}
	}
	counted := in.format.counted && declared > 0 && !in.ignoreLength
	a.LengthVerified = counted || container == whole
	problem := r.find(damage...)
	switch {
	case in.ignoreLength:
		problem = ""
	case len(r.fails) > 0:
		problem = r.fails[0].text
	case problem == "" && counted && declared != a.Samples:
		problem = "the header declares " + strconv.FormatInt(declared, 10) + " samples, and the file holds " + strconv.FormatInt(a.Samples, 10)
	case problem == "" && container == damaged:
		problem = "its frames are cut or damaged"
	}
	if problem != "" {
		a.Damaged, a.LengthVerified = true, false
		if !in.lenient {
			return Sound{}, nil, bad(problem)
		}
	}
	return a, r.warnings(), nil
}

var (
	headerLine   = regexp.MustCompile(`(?m)^(Channels|Sample Rate|Duration|Sample Encoding) *: (.+)$`)
	encodingBits = regexp.MustCompile(`^(\d+)-bit (.+)$`)
	sampleCount  = regexp.MustCompile(` = (\d+) samples `)
	// commentPart finds one quoted comment, or several lines of them, after the header.
	commentPart = regexp.MustCompile(`(?s)\n(?:Comment +: '(.*)'|Comments +: \n(.*))\n*$`)
)

// header reads what sox knows from the header, and gives the declared number of samples, or 0.
func (s *session) header(in source, name string, a *Sound) (int64, error) {
	if in.format.bare {
		a.Rate, a.Channels, a.Bits, a.Encoding = in.layout.rate, max(in.layout.channels, 1), in.layout.bits, in.layout.encoding
		return 0, nil
	}
	ended, err := s.exec(s.program([]string{"--i", name}))
	if err != nil {
		return 0, err
	}
	text, comments := string(ended.Stdout), ""
	if at := commentPart.FindStringSubmatchIndex(text); at != nil {
		parts := commentPart.FindStringSubmatch(text)
		text, comments = text[:at[0]], parts[1]+parts[2]
	}
	declared := int64(0)
	for _, parts := range headerLine.FindAllStringSubmatch(text, -1) {
		var err error
		switch parts[1] {
		case "Channels":
			a.Channels, err = strconv.Atoi(parts[2])
		case "Sample Rate":
			a.Rate, err = strconv.ParseFloat(parts[2], 64)
		case "Duration":
			count := sampleCount.FindStringSubmatch(parts[2])
			if count == nil {
				return 0, drift("header")
			}
			declared, err = strconv.ParseInt(count[1], 10, 64)
		default:
			a.Encoding = parts[2]
			if bits := encodingBits.FindStringSubmatch(parts[2]); bits != nil {
				a.Encoding = bits[2]
				a.Bits, err = strconv.Atoi(bits[1])
			}
		}
		if err != nil {
			return 0, drift("header")
		}
	}
	// sox exits 1 here for a whole HCOM file, so the fields tell whether the answer is complete.
	if a.Channels < 1 || !(a.Rate > 0) || a.Encoding == "" {
		return 0, drift("header")
	}
	a.commentText = strings.TrimSpace(comments)
	a.Comments = strings.FieldsFunc(a.commentText, func(r rune) bool { return r == '\n' })
	return declared, nil
}

// sameComments compares two comment texts. An MP3 file keeps them on one line, and sox writes a text without a key as Comment=text.
func sameComments(want, got string) bool {
	plain := func(text string) string {
		return strings.TrimPrefix(strings.Join(strings.Fields(text), " "), "Comment=")
	}
	return plain(want) == plain(got)
}

// capture runs a chain whose answer is on stdout or stderr.
func (s *session) capture(limit int, args ...string) (wrap.Ended, report, error) {
	p := s.program(append([]string{"-R", "--temp", s.dir}, args...))
	p.OutputLimit = limit
	ended, err := s.exec(p)
	if err != nil {
		return ended, report{}, err
	}
	return ended, s.report(ended), nil
}
