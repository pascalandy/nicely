package client

import (
	"slices"
	"strconv"
	"strings"
)

// timed sets one option on the chosen frames, and keeps the value of the others.
func (s *session) timed(r Request, set, keep string, holds func(frame) bool) (task, error) {
	t := s.edit()
	frames := s.list[0].frames
	chosen := make([]bool, len(frames))
	text, some := r.Flags["frames"]
	if some {
		list, err := s.selection(text)
		if err != nil {
			return t, err
		}
		for _, n := range list {
			chosen[n] = true
		}
		if len(frames) > maxFrames {
			return t, invalid("frames", "a selection holds at most %d frames", maxFrames)
		}
		for n, on := range chosen {
			option := keep
			if on {
				option = set
			}
			t.args = append(t.args, option, number(n))
		}
	} else {
		t.args = append([]string{set}, t.args...)
	}
	t.check = func(out *picture, f Facts, _ measured) error {
		if f.Frames != len(frames) {
			return errPromise
		}
		for n, one := range out.frames {
			if (!some || chosen[n]) && !holds(one) {
				return errPromise
			}
		}
		return nil
	}
	return t, nil
}

func delay(s *session, r Request) (task, error) {
	cs, err := r.integer("time", 0, 65535, -1)
	if err != nil {
		return task{}, err
	}
	if cs < 0 {
		return task{}, invalid("range", "delay needs --time")
	}
	return s.timed(r, "--delay="+strconv.Itoa(cs), "--same-delay", func(f frame) bool { return f.delay == cs })
}

func disposal(s *session, r Request) (task, error) {
	method := r.Flags["method"]
	code := slices.Index([]string{"none", "asis", "background", "previous"}, method)
	if code < 0 {
		return task{}, invalid("disposal", "%q is no disposal method", method)
	}
	t, err := s.timed(r, "--disposal="+method, "--same-disposal", func(f frame) bool { return f.disposal == code })
	// Another disposal shows other pictures.
	t.order = nil
	return t, err
}

func loop(s *session, r Request) (task, error) {
	turns, err := r.integer("count", 0, 65535, -1)
	if err != nil {
		return task{}, err
	}
	if (turns < 0) == !r.on("off") {
		return task{}, invalid("loop", "loop needs --count or --off")
	}
	option := "--no-loopcount"
	if turns >= 0 {
		option = "--loopcount=" + strconv.Itoa(turns)
	}
	t := s.edit(option)
	t.check = func(_ *picture, f Facts, _ measured) error { return promise(f.Loop == turns) }
	return t, nil
}

func comment(s *session, r Request) (task, error) {
	text := r.Flags["text"]
	if text == "" {
		return task{}, invalid("text", "the text is empty")
	}
	t := s.edit("--comment=" + text)
	want := s.list[0].comments + 1
	t.check = func(_ *picture, f Facts, _ measured) error { return promise(f.Comments == want) }
	return t, nil
}

func name(s *session, r Request) (task, error) {
	text := r.Flags["name"]
	if !frameName.MatchString(text) {
		return task{}, invalid("name", "%q is no frame name", text)
	}
	list, err := s.selection(r.Flags["frame"])
	if err != nil {
		return task{}, err
	}
	if len(list) != 1 {
		return task{}, invalid("run", "%q is not one frame", r.Flags["frame"])
	}
	n, t := list[0], s.edit()
	for i, one := range s.list[0].frames {
		if i != n && one.name == text {
			return t, invalid("name", "frame %d has the name %s", i, text)
		}
	}
	// The name goes to the next frame, so the frames before it come first.
	if n > 0 {
		t.args = append(t.args, "#0-"+strconv.Itoa(n-1))
	}
	t.args = append(t.args, "--name="+text, number(n))
	if last := len(t.order) - 1; n < last {
		t.args = append(t.args, number(n+1)+"-"+strconv.Itoa(last))
	}
	t.check = func(out *picture, f Facts, _ measured) error {
		return promise(f.Frames == len(t.order) && out.frames[n].name == text)
	}
	return t, nil
}

// marked adds one extension.
func (s *session) marked(args ...string) task {
	t := s.edit(args...)
	want := s.list[0].extensions + 1
	t.check = func(_ *picture, f Facts, _ measured) error { return promise(f.Extensions == want) }
	return t
}

func appExtension(s *session, r Request) (task, error) {
	app, data := r.Flags["app"], r.Flags["data"]
	if app == "" || len(app) > 11 || app == "NETSCAPE2.0" || app == "ANIMEXTS1.0" {
		return task{}, invalid("app", "%q is no application name", app)
	}
	if data == "" {
		return task{}, invalid("text", "the data is empty")
	}
	return s.marked("--app-extension", app, data), nil
}

func extension(s *session, r Request) (task, error) {
	n, err := r.integer("number", 0, 254, -1)
	if err != nil {
		return task{}, err
	}
	// These numbers are the text, name, control, and comment blocks, which a reader takes for something else.
	if n < 0 || n == 1 || n == labelName || n == labelControl || n == labelComment {
		return task{}, invalid("number", "the extension number %d has a meaning of its own", n)
	}
	data := r.Flags["data"]
	if data == "" {
		return task{}, invalid("text", "the data is empty")
	}
	return s.marked("--extension", strconv.Itoa(n), data), nil
}

func strip(s *session, r Request) (task, error) {
	var args []string
	for _, part := range []string{"comments", "names", "extensions"} {
		if r.on(part) {
			args = append(args, "--no-"+part)
		}
	}
	if len(args) == 0 {
		return task{}, invalid("strip", "strip needs --comments, --names, or --extensions")
	}
	t := s.edit(args...)
	all := strings.Join(args, " ")
	t.check = func(_ *picture, f Facts, _ measured) error {
		gone := func(part string, left int) bool { return left == 0 || !strings.Contains(all, part) }
		return promise(gone("comments", f.Comments) && gone("names", f.Names) && gone("extensions", f.Extensions))
	}
	return t, nil
}
