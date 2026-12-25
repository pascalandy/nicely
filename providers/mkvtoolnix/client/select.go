package client

import (
	"cmp"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/text/language"
)

// input is one file of a mux, with the tracks that the output keeps.
type input struct {
	path string
	Media
	keep map[int]bool
	// options come before the path on the command line.
	options []string
}

// kinds holds each track type in the order of the output, with the options of mkvmerge that keep and drop it.
var kinds = []struct{ kind, flag, keep, drop string }{
	{video, "video-tracks", "--video-tracks", "--no-video"},
	{audio, "audio-tracks", "--audio-tracks", "--no-audio"},
	{subtitles, "subtitle-tracks", "--subtitle-tracks", "--no-subtitles"},
	// No flag selects the buttons of a DVD, so the output keeps them.
	{kind: "buttons"},
}

// drops maps each flag that takes the number of a file to its option.
var drops = []struct{ flag, option string }{
	{"drop-chapters", "--no-chapters"},
	{"drop-global-tags", "--no-global-tags"},
	{"drop-track-tags", "--no-track-tags"},
	{"drop-attachments", "--no-attachments"},
}

func fileNumber(flag, text string, inputs []input) (int, error) {
	n, err := strconv.ParseUint(text, 10, 16)
	if err != nil || n >= uint64(len(inputs)) {
		return 0, invalid("file-number", "--%s %s", flag, text)
	}
	return int(n), nil
}

// choose keeps the tracks that FILE:none or FILE:TRACK,TRACK names. A track is an ID or a language.
func choose(lists map[string][]string, inputs []input) error {
	for i := range inputs {
		inputs[i].keep = map[int]bool{}
		for _, t := range inputs[i].Tracks {
			inputs[i].keep[t.ID] = true
		}
	}
	for _, k := range kinds {
		chosen := map[int]bool{}
		for _, text := range lists[k.flag] {
			number, wanted, found := strings.Cut(text, ":")
			at, err := fileNumber(k.flag, number, inputs)
			if err != nil {
				return err
			}
			if !found || wanted == "" || chosen[at] {
				return invalid("tracks", "--%s %s", k.flag, text)
			}
			chosen[at] = true
			if err := inputs[at].choose(k.kind, k.flag, wanted); err != nil {
				return err
			}
			var ids []string
			for _, t := range inputs[at].Tracks {
				if t.Type == k.kind && inputs[at].keep[t.ID] {
					ids = append(ids, strconv.Itoa(t.ID))
				}
			}
			option := []string{k.drop}
			if len(ids) > 0 {
				option = []string{k.keep, strings.Join(ids, ",")}
			}
			inputs[at].options = append(inputs[at].options, option...)
		}
	}
	for _, d := range drops {
		for _, text := range lists[d.flag] {
			at, err := fileNumber(d.flag, text, inputs)
			if err != nil {
				return err
			}
			inputs[at].options = append(inputs[at].options, d.option)
		}
	}
	return nil
}

func (in *input) choose(kind, flag, wanted string) error {
	keep := map[int]bool{}
	if wanted != "none" {
		for name := range strings.SplitSeq(wanted, ",") {
			found := false
			for _, t := range in.Tracks {
				if t.Type == kind && t.named(name) {
					keep[t.ID], found = true, true
				}
			}
			if !found {
				return refused(CodeTrackNotFound, "track", in.path, "--%s %s", flag, name)
			}
		}
	}
	for _, t := range in.Tracks {
		if t.Type == kind {
			in.keep[t.ID] = keep[t.ID]
		}
	}
	return nil
}

// named tells whether a name is the ID or the language of a track. The language fr also names a track in fr-CA.
func (t Track) named(name string) bool {
	if id, err := strconv.Atoi(name); err == nil {
		return id == t.ID
	}
	tag := t.text("language_ietf")
	base, _, _ := strings.Cut(tag, "-")
	return name != "" && (strings.EqualFold(name, tag) || strings.EqualFold(name, base) || sameLanguage(name, t.text("language")))
}

// sameLanguage compares two codes of a language, such as fr, fra, and fre.
func sameLanguage(a, b string) bool {
	x, xErr := language.Parse(a)
	y, yErr := language.Parse(b)
	return strings.EqualFold(a, b) || xErr == nil && yErr == nil && x == y
}

// planned is one track of the output, by its file and its ID there.
type planned struct {
	file int
	Track
}

// order gives the tracks of the output. The tracks that the caller lists come first, then the rest by type.
func order(text string, inputs []input) ([]planned, error) {
	var rest []planned
	for i, in := range inputs {
		for _, t := range in.Tracks {
			if in.keep[t.ID] {
				rest = append(rest, planned{i, t})
			}
		}
	}
	if len(rest) == 0 {
		return nil, refused(CodeNoContent, "no-tracks", inputs[0].path, "no track is left")
	}
	rank := func(p planned) int {
		return slices.IndexFunc(kinds, func(k struct{ kind, flag, keep, drop string }) bool { return k.kind == p.Type })
	}
	slices.SortStableFunc(rest, func(a, b planned) int { return cmp.Compare(rank(a), rank(b)) })
	if text == "" {
		return rest, nil
	}
	var first []planned
	for pair := range strings.SplitSeq(text, ",") {
		number, id, _ := strings.Cut(pair, ":")
		file, fErr := strconv.Atoi(number)
		track, tErr := strconv.Atoi(id)
		if fErr != nil || tErr != nil {
			return nil, invalid("track-order", "--track-order %s", text)
		}
		at := slices.IndexFunc(rest, func(p planned) bool { return p.file == file && p.ID == track })
		if at < 0 {
			return nil, refused(CodeTrackNotFound, "track", inputs[0].path, "--track-order %s", pair)
		}
		first = append(first, rest[at])
		rest = slices.Delete(rest, at, at+1)
	}
	return append(first, rest...), nil
}

func orderArg(tracks []planned) string {
	var pairs []string
	for _, t := range tracks {
		pairs = append(pairs, strconv.Itoa(t.file)+":"+strconv.Itoa(t.ID))
	}
	return strings.Join(pairs, ",")
}
