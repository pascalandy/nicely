package client

import (
	"context"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

// infoLimit bounds the text of opusinfo, which holds each tag, such as the words of a song.
const infoLimit = 1 << 25

// Stream is what opusinfo tells of one Opus stream. Empty is true when no sound follows the headers.
type Stream struct {
	Number, PreSkip, Channels, Rate, Pictures int
	Serial                                    int64
	Encoder                                   string
	Comments                                  []string
	Gain, Seconds, Bitrate, Overhead          float64
	PacketMS                                  float64
	Bytes                                     int64
	Constant, Empty                           bool
}

// Info is the answer of opusinfo on one file.
type Info struct {
	Streams          []Stream
	Warnings, Errors []string
}

// Info describes and checks one Opus file. It reads the problems from a second run, whose text never holds a tag.
func (c Client) Info(ctx context.Context, call provider.Call, input string) (Info, error) {
	if err := checkInput(input); err != nil {
		return Info{}, err
	}
	quiet, problems, err := c.opusinfo(ctx, call, input, "-q")
	if err != nil {
		return Info{}, err
	}
	info, err := parseProblems(quiet)
	if err != nil || problems != (len(info.Warnings)+len(info.Errors) > 0) {
		return Info{}, errDrift
	}
	for _, e := range info.Errors {
		if strings.HasPrefix(e, "ERROR: No Ogg data found") {
			return Info{}, &FileError{CodeFormatUnsupported, input, "decode"}
		}
	}
	full, again, err := c.opusinfo(ctx, call, input)
	if err != nil {
		return Info{}, err
	}
	full, tags, err := hideTags(input, full)
	if err != nil {
		return Info{}, err
	}
	if again != problems {
		return Info{}, errDrift
	}
	if info.Streams, err = parseStreams(full, tags); err != nil {
		return Info{}, err
	}
	if len(info.Streams) == 0 {
		return Info{}, &FileError{CodeFormatUnsupported, input, "decode"}
	}
	return info, nil
}

// opusinfo exits 1 when it reported a problem of the file.
func (c Client) opusinfo(ctx context.Context, call provider.Call, input string, flags ...string) (text string, problems bool, err error) {
	path := local(input)
	p := c.program(inspector, append(flags, "--", path))
	p.OutputLimit = infoLimit
	ended, problem := wrap.Exec(ctx, call, p)
	if problem != nil {
		return "", false, &WrapError{*problem}
	}
	text, found := strings.CutPrefix(string(ended.Stdout), "Processing file \""+path+"\"...\n\n")
	if !found || ended.Exit != 0 && ended.Exit != 1 {
		return "", false, errDrift
	}
	return text, ended.Exit == 1, nil
}

// parseProblems splits the quiet text. A line without a known start continues the problem before it.
func parseProblems(text string) (Info, error) {
	var info Info
	var last *string
	for line := range strings.Lines(text) {
		line = strings.TrimSpace(line)
		switch {
		case line == "":
		case strings.HasPrefix(line, "ERROR"), strings.HasPrefix(line, "Could not find a processor"):
			info.Errors = append(info.Errors, line)
			last = &info.Errors[len(info.Errors)-1]
		case strings.HasPrefix(line, "WARNING"), strings.HasPrefix(line, "Invalid/corrupted comments"), strings.HasPrefix(line, "Negative or zero granulepos"):
			info.Warnings = append(info.Warnings, line)
			last = &info.Warnings[len(info.Warnings)-1]
		case last == nil:
			return info, errDrift
		default:
			*last += " " + line
		}
	}
	return info, nil
}

// hideTags puts a mark in the place of each tag, because a tag can hold any line of opusinfo.
// The program ends each text before a zero byte, so a mark that starts with one is no text of it.
func hideTags(path, text string) (string, []string, error) {
	var links []*Link
	var tags []string
	err := verifyFile(path, func(r io.Reader) error {
		// The problems of a damaged file come from opusinfo. The tags before the damage still count.
		links, _ = readOpus(r, false)
		return nil
	})
	at := 0
	for _, l := range links {
		for _, tag := range l.Comments {
			if text, ok := pictureText(tag); ok {
				tag = text
			}
			line := "\t" + tag + "\n"
			found := strings.Index(text[at:], line)
			if found < 0 {
				continue
			}
			mark := "\t\x00" + strconv.Itoa(len(tags)) + "\n"
			text = text[:at+found] + mark + text[at+found+len(line):]
			at += found + len(mark)
			tags = append(tags, tag)
		}
	}
	return text, tags, err
}

// parseStreams reads each block from "New logical stream" to its facts. Tags come before the facts of their stream.
func parseStreams(text string, hidden []string) ([]Stream, error) {
	var list []Stream
	for number := 1; ; number++ {
		start := fmt.Sprintf("New logical stream (#%d, serial: ", number)
		at := strings.Index(text, start)
		if at < 0 {
			return list, nil
		}
		text = text[at+len(start):]
		block := text
		if end := strings.Index(text, fmt.Sprintf("\nNew logical stream (#%d, serial: ", number+1)); end >= 0 {
			block = text[:end+1]
		}
		serial, rest, _ := strings.Cut(block, "): type ")
		kind, rest, _ := strings.Cut(rest, "\n")
		if kind != "opus" {
			continue
		}
		s := Stream{Number: number}
		var err error
		if s.Serial, err = strconv.ParseInt(serial, 16, 64); err != nil {
			return nil, errDrift
		}
		title := fmt.Sprintf("Opus stream %d:\n", number)
		facts := strings.LastIndex(rest, title)
		if facts < 0 {
			return nil, errDrift
		}
		s.tags(rest[:facts], hidden)
		if err := s.facts(rest[facts+len(title):]); err != nil {
			return nil, err
		}
		list = append(list, s)
	}
}

func (s *Stream) add(tag string) {
	s.Comments = append(s.Comments, tag)
	if isPicture(tag) {
		s.Pictures++
	}
}

// tags reads the lines before the facts. A line without a tab continues the tag before it, as in the words of a song.
func (s *Stream) tags(text string, hidden []string) {
	head, tags, _ := strings.Cut(text, "User comments section follows...\n")
	for line := range strings.Lines(head) {
		if encoder, found := strings.CutPrefix(line, "Encoded with "); found {
			s.Encoder = strings.TrimSuffix(encoder, "\n")
		}
	}
	for line := range strings.Lines(tags) {
		line = strings.TrimSuffix(line, "\n")
		tag, found := strings.CutPrefix(line, "\t")
		switch {
		case strings.HasPrefix(line, "WARNING: "):
		case strings.HasPrefix(tag, "\x00"):
			if n, err := strconv.Atoi(tag[1:]); err == nil && n < len(hidden) {
				s.add(hidden[n])
			}
		case found:
			s.add(tag)
		case len(s.Comments) > 0:
			s.Comments[len(s.Comments)-1] += "\n" + line
		}
	}
}

func (s *Stream) facts(text string) error {
	found := map[string]bool{}
	scan := func(name, value, format string, into ...any) bool {
		n, _ := fmt.Sscanf(value, format, into...)
		found[name] = n == len(into)
		return found[name]
	}
	for line := range strings.Lines(text) {
		name, value, _ := strings.Cut(strings.TrimSpace(line), ":")
		value = strings.TrimSpace(value)
		ok := true
		switch name {
		case "Pre-skip":
			ok = scan(name, value, "%d", &s.PreSkip)
		case "Playback gain":
			ok = scan(name, value, "%g dB", &s.Gain)
		case "Channels":
			ok = scan(name, value, "%d", &s.Channels)
		case "Original sample rate":
			ok = scan(name, value, "%d Hz", &s.Rate)
		case "Packet duration":
			ok = scan(name, value, "%fms (max)", &s.PacketMS)
		case "Total data length":
			ok = scan(name, value, "%d bytes (overhead: %f%%)", &s.Bytes, &s.Overhead)
		case "Playback length":
			var minutes, seconds, millis int64
			ok = scan(name, value, "%dm:%d.%ds", &minutes, &seconds, &millis)
			s.Seconds = float64(minutes*60000+seconds*1000+millis) / 1000
		case "Average bitrate":
			ok = scan(name, value, "%g kbit/s", &s.Bitrate)
			s.Constant = strings.HasSuffix(value, "(hard-CBR)")
		case "WARNING":
			s.Empty = s.Empty || value == fmt.Sprintf("stream %d is empty", s.Number)
		}
		if !ok {
			return errDrift
		}
	}
	for _, name := range []string{"Pre-skip", "Playback gain", "Channels", "Packet duration", "Total data length", "Playback length", "Average bitrate"} {
		if !s.Empty && !found[name] {
			return errDrift
		}
	}
	return nil
}
