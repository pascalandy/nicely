package client

import (
	"errors"
	"strconv"
)

// task is what one command asks of gifsicle, and what its result must hold.
type task struct {
	// args holds the options and the inputs, without the output.
	args []string
	// order names the source of each frame of the result. It is nil when the result must not show the same frames.
	order []place
	view  view
	// join lets the result join equal frames that follow each other.
	join bool
	// check compares the result with the request.
	check func(out *picture, f Facts, m measured) error
	// read holds the other files that the command reads.
	read []string
	// parts holds the frames to save apart. It is nil for one result.
	parts  []int
	byName bool
}

// plans gives the task of each command that writes. Each one checks the values that gifsicle takes in silence.
var plans = map[string]func(*session, Request) (task, error){
	"merge": merge, "explode": explode, "select": selectFrames, "delete": deleteFrames,
	"insert": change, "append": change, "replace": change,
	"resize": resize, "crop": crop, "rotate": rotate, "flip": flip, "screen": screen, "position": position,
	"optimize": optimize, "unoptimize": unoptimize, "colors": reduce, "palette": palette, "recolor": recolor, "colormap": remap,
	"transparent": transparent, "background": background, "interlace": interlace,
	"delay": delay, "disposal": disposal, "loop": loop,
	"comment": comment, "name": name, "app-extension": appExtension, "extension": extension, "strip": strip,
}

var (
	errPromise = errors.New("the result of gifsicle does not match the request")
	errReport  = errors.New("the report of gifsicle does not match the file")
)

func promise(ok bool) error {
	if !ok {
		return errPromise
	}
	return nil
}

// edit is a task on the first input whose frames stay in place.
func (s *session) edit(options ...string) task {
	t := task{args: append(options, s.copies[0])}
	for i := range s.list[0].frames {
		t.order = append(t.order, place{0, i})
	}
	return t
}

// sources names inputs of the call, each one after the option for whole pictures or against them.
// A frame that shows only a change would break when it moves, so it must become a whole picture first.
// gifsicle refuses that step for some inputs whose frames are whole already, so those skip it.
func (s *session) sources(from, to int) []string {
	var words []string
	for i := from; i < to; i++ {
		option := "--no-unoptimize"
		if p := s.list[i]; len(p.frames) > 1 && !p.whole() {
			option = "--unoptimize"
		}
		words = append(words, option, s.copies[i])
	}
	return words
}

func number(n int) string { return "#" + strconv.Itoa(n) }

func numbers(list []int) []string {
	words := make([]string, len(list))
	for i, n := range list {
		words[i] = number(n)
	}
	return words
}
