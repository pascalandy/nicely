package client

import (
	"context"
	"maps"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
)

// Request describes one call that writes Matroska files. Verb is the last word of the command.
type Request struct {
	Verb, Output string
	Inputs       []string
	// Flags and Lists hold the flags of the call by name.
	Flags         map[string]string
	Lists         map[string][]string
	DryRun, Force bool
}

func (r Request) on(flag string) bool { return r.Flags[flag] == "true" }

// webm tells whether the output is WebM. mkvmerge also decides that from the name of the output.
func (r Request) webm() bool {
	return r.on("webm") || strings.EqualFold(filepath.Ext(r.Output), ".webm")
}

// plan is a checked call: what mkvmerge gets, and what its output must hold.
type plan struct {
	args     []string
	tracks   []planned
	changes  []change
	settings []expectation
	files    sidecars
	source   []input
}

// expectation is one setting of the whole file, which the output must show.
type expectation func(Media) bool

var interval = regexp.MustCompile(`^` + timeText + `$`)

// textLimit bounds a title, and each other text that is no path.
const textLimit = 1024

// namesFile holds the settings of a track whose value is a path.
var namesFile = map[string]bool{"timestamps": true, "track-tags": true}

// check refuses what the call alone shows, before any program runs.
func (r Request) check() ([]change, error) {
	changes, err := readChanges(r.Lists)
	if err != nil {
		return nil, err
	}
	if len(r.Inputs) < 2 && (r.Verb == "append" || r.Verb == "join") {
		return nil, invalid("two-inputs", "one input")
	}
	if every, set := r.Flags["chapter-every"]; set && (!interval.MatchString(every) || nanoseconds(every) <= 0) {
		return nil, invalid("chapter-every", "--chapter-every %s", every)
	}
	if _, set := r.Flags["chapter-name"]; set && r.Flags["chapter-every"] == "" && !r.on("chapter-per-file") {
		return nil, invalid("chapter-name", "--chapter-name")
	}
	if _, set := r.Flags["chapters"]; set && r.Flags["chapter-every"] != "" {
		return nil, invalid("chapter-source", "--chapters, --chapter-every")
	}
	for _, name := range slices.Sorted(maps.Keys(r.Flags)) {
		if value := r.Flags[name]; !utf8.ValidString(value) || strings.ContainsRune(value, 0) || len(value) > textLimit && name != "chapters" && name != "global-tags" {
			return nil, invalid("text", "--%s", name)
		}
	}
	for _, name := range slices.Sorted(maps.Keys(r.Lists)) {
		for _, value := range r.Lists[name] {
			if !utf8.ValidString(value) || strings.ContainsRune(value, 0) || len(value) > textLimit && name != "attach" && !namesFile[name] {
				return nil, invalid("text", "--%s", name)
			}
		}
	}
	if !utf8.ValidString(r.Output) {
		return nil, invalid("output", "the path is not UTF-8 text")
	}
	paths := append(append(slices.Clone(r.Inputs), r.Lists["attach"]...), r.Flags["chapters"], r.Flags["global-tags"])
	for _, ch := range changes {
		if namesFile[ch.flag] {
			paths = append(paths, ch.value)
		}
	}
	for _, path := range paths {
		if path == "" {
			continue
		}
		if err := checkInput(path); err != nil {
			return nil, err
		}
		if err := platform.CheckDistinctPaths(path, r.Output); err != nil {
			return nil, invalid("output", "%s", err)
		}
	}
	return changes, nil
}

// prepare reads each input, and turns the call into arguments. The caller closes the files of the plan.
func (c Client) prepare(ctx context.Context, call provider.Call, r Request, changes []change) (plan, error) {
	p := plan{changes: changes}
	for _, path := range r.Inputs {
		m, err := c.source(ctx, call, path)
		if err != nil {
			return p, err
		}
		p.source = append(p.source, input{path: path, Media: m})
	}
	if err := r.compatible(p.source); err != nil {
		return p, err
	}
	if err := choose(r.Lists, p.source); err != nil {
		return p, err
	}
	sources := p.source
	if r.Verb == "append" || r.Verb == "join" {
		sources = sources[:1]
	}
	var err error
	if p.tracks, err = order(r.Flags["track-order"], sources); err != nil {
		return p, err
	}
	if err := p.change(); err != nil {
		return p, err
	}
	if err := p.global(r); err != nil {
		return p, err
	}
	p.args = append(p.args, "--track-order", orderArg(p.tracks))
	p.operands(r)
	return p, nil
}

// change turns each setting of a track into an option of its file.
func (p *plan) change() error {
	for _, ch := range p.changes {
		at := slices.IndexFunc(p.tracks, func(t planned) bool { return t.file == ch.file && t.ID == ch.track })
		if at < 0 || ch.kind != "" && p.tracks[at].Type != ch.kind {
			path := p.source[0].path
			if ch.file < len(p.source) {
				path = p.source[ch.file].path
			}
			return refused(CodeTrackNotFound, "track", path, "--%s %d:%d", ch.flag, ch.file, ch.track)
		}
		value := ch.value
		if namesFile[ch.flag] {
			hint := map[string]string{"timestamps": "timestamps", "track-tags": "tags"}[ch.flag]
			copied, err := p.files.add(value, hint)
			if err != nil {
				return err
			}
			value = copied
		}
		in := &p.source[ch.file]
		in.options = append(in.options, ch.option, strconv.Itoa(ch.track)+":"+value)
	}
	return nil
}

func (p *plan) expect(e expectation) { p.settings = append(p.settings, e) }

// global adds the options of the whole file. mkvmerge wants the language of chapters before their file.
func (p *plan) global(r Request) error {
	f := r.Flags
	if r.webm() {
		p.args = append(p.args, "--webm")
	}
	if title, set := f["title"]; set {
		p.args = append(p.args, "--title", textArg(title))
		p.expect(func(m Media) bool { return m.Title() == title })
	}
	if f["default-language"] != "" {
		p.args = append(p.args, "--default-language", textArg(f["default-language"]))
		p.expect(p.languageFilled(f["default-language"]))
	}
	if f["chapter-language"] != "" {
		p.args = append(p.args, "--chapter-language", textArg(f["chapter-language"]))
	}
	hasChapters := func(m Media) bool { return m.ChapterCount() > 0 }
	if path := f["chapters"]; path != "" {
		copied, err := p.files.add(path, "chapters")
		if err != nil {
			return err
		}
		p.args = append(p.args, "--chapters", copied)
		p.expect(hasChapters)
	}
	if name, set := f["chapter-name"]; set {
		p.args = append(p.args, "--generate-chapters-name-template", textArg(name))
	}
	if f["chapter-every"] != "" {
		p.args = append(p.args, "--generate-chapters", "interval:"+f["chapter-every"])
		p.expect(hasChapters)
	}
	if r.on("chapter-per-file") {
		p.args = append(p.args, "--generate-chapters", "when-appending")
		p.expect(func(m Media) bool { return m.ChapterCount() >= len(r.Inputs) })
	}
	if path := f["global-tags"]; path != "" {
		copied, err := p.files.add(path, "tags")
		if err != nil {
			return err
		}
		p.args = append(p.args, "--global-tags", copied)
		p.expect(func(m Media) bool { return m.GlobalTagCount() > 0 })
	}
	for _, path := range r.Lists["attach"] {
		name := filepath.Base(path)
		p.args = append(p.args, "--attach-file", pathArg(path))
		p.expect(func(m Media) bool {
			return slices.ContainsFunc(m.Attachments, func(a Attachment) bool { return a.FileName == name })
		})
	}
	if f["seed"] != "" {
		p.args = append(p.args, "--deterministic", textArg(f["seed"]))
		p.expect(func(m Media) bool { return m.Container.Properties.Date == "" })
	}
	if r.on("no-date") {
		p.args = append(p.args, "--no-date")
		p.expect(func(m Media) bool { return m.Container.Properties.Date == "" })
	}
	if r.on("stop-after-video") {
		p.args = append(p.args, "--stop-after-video-ends")
	}
	if f["append-mode"] != "" {
		p.args = append(p.args, "--append-mode", f["append-mode"])
	}
	return nil
}

// languageFilled tells that each track without a language got the default one.
func (p *plan) languageFilled(language string) expectation {
	return func(m Media) bool {
		for i, t := range p.tracks {
			named := t.text("language")+t.text("language_ietf") != "" || slices.ContainsFunc(p.changes, func(c change) bool {
				return c.flag == "language" && c.file == t.file && c.track == t.ID
			})
			if !named && !trackSettings["language"].seen(m.Tracks[i], language) {
				return false
			}
		}
		return true
	}
}

const programStream = "MPEG program stream"

// operands adds each input after its own options.
func (p *plan) operands(r Request) {
	if r.Verb == "join" {
		p.args = append(p.args, "(")
		for _, in := range p.source {
			p.args = append(p.args, pathArg(in.path))
		}
		p.args = append(p.args, ")")
		return
	}
	for i, in := range p.source {
		if r.Verb == "append" && i > 0 {
			p.args = append(p.args, "+")
		}
		p.args = append(p.args, in.options...)
		if in.Container.Type == programStream {
			// The brackets keep mkvmerge from adding the next files of a numbered series.
			p.args = append(p.args, "(", pathArg(in.path), ")")
			continue
		}
		p.args = append(p.args, pathArg(in.path))
	}
}

// compatible refuses files that mkvmerge would join only in part.
func (r Request) compatible(inputs []input) error {
	first := inputs[0]
	for i, in := range inputs {
		switch r.Verb {
		case "append":
			same := len(in.Tracks) == len(first.Tracks)
			for n := 0; same && n < len(in.Tracks); n++ {
				a, b := first.Tracks[n], in.Tracks[n]
				same = a.ID == b.ID && a.Type == b.Type && a.Codec == b.Codec
			}
			if !same {
				return refused(CodeIncompatible, "append", in.path, "input %d has other tracks than input 0", i)
			}
		case "join":
			if kind := in.Container.Type; kind != first.Container.Type || kind != programStream && kind != "MPEG transport stream" {
				return refused(CodeIncompatible, "join", in.path, "%s", kind)
			}
		}
	}
	return nil
}
