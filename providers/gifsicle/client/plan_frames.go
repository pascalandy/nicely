package client

import (
	"slices"
	"strconv"
)

func merge(s *session, r Request) (task, error) {
	if len(s.list) < 2 {
		return task{}, invalid("merge", "merge needs two GIFs or more")
	}
	t := task{}
	cs, err := r.integer("delay", 0, 65535, -1)
	if err != nil {
		return t, err
	}
	turns, err := r.integer("loop", 0, 65535, -1)
	if err != nil {
		return t, err
	}
	if cs >= 0 {
		t.args = append(t.args, "--delay="+strconv.Itoa(cs))
	}
	if turns >= 0 {
		t.args = append(t.args, "--loopcount="+strconv.Itoa(turns))
	}
	t.args = append(t.args, s.sources(0, len(s.list))...)
	return t, s.joined(&t, func(f Facts) bool { return (cs < 0 || f.Delay == cs*10) && (turns < 0 || f.Loop == turns) })
}

// joined expects the frames of every input, one input after the other.
func (s *session) joined(t *task, also func(Facts) bool) error {
	for i, p := range s.list {
		for n := range p.frames {
			t.order = append(t.order, place{i, n})
		}
	}
	return s.arranged(t, also)
}

// arranged checks that the result has the frames of the order, on a canvas that fits them all.
func (s *session) arranged(t *task, also func(Facts) bool) error {
	for _, p := range s.list {
		w, h := p.canvas()
		t.view.width, t.view.height = max(t.view.width, w), max(t.view.height, h)
	}
	if !fits(t.view.width, t.view.height, len(t.order)) {
		return &LargeError{s.names[0]}
	}
	want := len(t.order)
	t.check = func(_ *picture, f Facts, _ measured) error {
		return promise(f.Frames == want && (also == nil || also(f)))
	}
	return nil
}

func selectFrames(s *session, r Request) (task, error) {
	list, err := s.selection(r.Flags["frames"])
	if err != nil {
		return task{}, err
	}
	t := task{args: append(s.sources(0, 1), numbers(list)...)}
	total := 0
	for _, n := range list {
		t.order = append(t.order, place{0, n})
		total += s.list[0].frames[n].delay * 10
	}
	return t, s.arranged(&t, func(f Facts) bool { return f.DurationMS == total })
}

func deleteFrames(s *session, r Request) (task, error) {
	list, err := s.selection(r.Flags["frames"])
	if err != nil {
		return task{}, err
	}
	slices.Sort(list)
	list = slices.Compact(list)
	t := task{args: append(append(s.sources(0, 1), "--delete"), numbers(list)...)}
	for n := range s.list[0].frames {
		if !slices.Contains(list, n) {
			t.order = append(t.order, place{0, n})
		}
	}
	if len(t.order) == 0 {
		return t, invalid("delete", "no frame would stay")
	}
	return t, s.arranged(&t, nil)
}

// change adds other GIFs before a frame, at the end, or in the place of some frames.
func change(s *session, r Request) (task, error) {
	count := len(s.list[0].frames)
	from, to := count, count
	words := []string{"--append"}
	if text := r.Flags[map[string]string{"insert": "before", "replace": "frames"}[r.Verb]]; r.Verb != "append" {
		list, err := s.selection(text)
		if err != nil {
			return task{}, err
		}
		from, to = list[0], list[len(list)-1]+1
		inOrder := true
		for i, n := range list {
			inOrder = inOrder && n == from+i
		}
		if !inOrder || r.Verb == "insert" && len(list) != 1 {
			return task{}, invalid("run", "%q is not one frame, or one run of frames in order", text)
		}
		words = []string{"--insert-before", number(from)}
		if r.Verb == "insert" {
			to = from
		} else {
			words = []string{"--replace", number(from) + "-" + strconv.Itoa(to-1)}
		}
	}
	t := task{args: append(append(s.sources(0, 1), words...), s.sources(1, len(s.list))...)}
	for n := range from {
		t.order = append(t.order, place{0, n})
	}
	for i, p := range s.list[1:] {
		for n := range p.frames {
			t.order = append(t.order, place{i + 1, n})
		}
	}
	for n := to; n < count; n++ {
		t.order = append(t.order, place{0, n})
	}
	return t, s.arranged(&t, nil)
}

func explode(s *session, r Request) (task, error) {
	p := s.list[0]
	t := task{byName: r.on("by-name")}
	for n := range p.frames {
		t.parts = append(t.parts, n)
	}
	if text, ok := r.Flags["frames"]; ok {
		list, err := s.selection(text)
		if err != nil {
			return t, err
		}
		slices.Sort(list)
		t.parts = slices.Compact(list)
	}
	if len(t.parts) > maxFrames {
		return t, invalid("frames", "a selection holds at most %d frames", maxFrames)
	}
	if t.byName {
		t.args = append(t.args, "--explode-by-name")
		seen := map[string]bool{}
		for _, n := range t.parts {
			name := p.frames[n].name
			if name != "" && (!frameName.MatchString(name) || seen[name]) {
				return t, invalid("names", "the frame name %q cannot name one file", name)
			}
			seen[name] = true
		}
	} else {
		t.args = append(t.args, "--explode")
	}
	t.args = append(append(t.args, s.sources(0, 1)...), numbers(t.parts)...)
	return t, nil
}
