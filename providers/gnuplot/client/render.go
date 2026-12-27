package client

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

const terminals = "block caca cairolatex canvas cgm context domterm dpu414 dumb dxf emf epscairo epslatex epson_180dpi epson_60dpi epson_lx800 fig gif hp500c hpdj hpgl hpljii hppj jpeg kittycairo kittygd lua nec_cp6 okidata pbm pcl5 pdfcairo pict2e png pngcairo postscript pslatex pstex pstricks sixelgd sixeltek starc svg tandy_60dpi tek40xx tek410x texdraw tikz tkcanvas vttek webp xlib xterm"

type Artifact struct {
	Output   platform.FileOutput
	Occupied bool
	Content  []byte
	produce  func() ([]byte, *contract.Outcome)
}

func (a *Artifact) Publish() (int64, *contract.Outcome, error) {
	var issue *contract.Outcome
	n, err := a.Output.Publish(func(path string) error {
		a.Content, issue = a.produce()
		if issue != nil {
			return os.ErrInvalid
		}
		return os.WriteFile(path, a.Content, 0o600)
	}, func(r io.Reader) error {
		data, e := io.ReadAll(io.LimitReader(r, int64(len(a.Content)+1)))
		if e != nil || !bytes.Equal(data, a.Content) {
			return os.ErrInvalid
		}
		return nil
	})
	return n, issue, err
}

// Render never places a caller-supplied filename in the gnuplot language.
func Render(ctx context.Context, c provider.Call, m []byte) (Artifact, *contract.Outcome) {
	p := program(m)
	var a Artifact
	if _, problem := wrap.Check(ctx, c, p); problem != nil {
		return a, problem
	}
	save := c.Path == "gnuplot save"
	term, kind, input := "dumb", "script", c.Args[0]
	if !save {
		term, kind, input = c.Args[0], c.Args[1], c.Args[2]
	}
	if !slices.Contains(strings.Fields(terminals), term) {
		return a, bad(c)
	}
	a.Output.Path = c.Args[len(c.Args)-1]
	if kind != "function" && kind != "surface" && platform.CheckDistinctPaths(input, a.Output.Path) != nil {
		return a, bad(c)
	}
	err := a.Output.Check()
	a.Occupied = errors.Is(err, os.ErrExist)
	if err != nil && !a.Occupied {
		return a, bad(c)
	}
	var line string
	var ok bool
	if kind == "script" {
		raw, e := read(input, 1024)
		if e != nil {
			return a, unreadable(c)
		}
		plan := plotPlan{vars: " x pi "}
		line, ok = plan.script(raw)
	} else {
		line, ok = source(kind, input)
	}
	if !ok {
		return a, bad(c)
	}
	a.produce = func() ([]byte, *contract.Outcome) { return render(ctx, c, p, term, line, save) }
	return a, nil
}

func render(ctx context.Context, c provider.Call, p wrap.Program, term, line string, save bool) ([]byte, *contract.Outcome) {
	var content []byte
	dir, err := os.MkdirTemp("/tmp", "gnuplot-")
	failure := func() ([]byte, *contract.Outcome) { _, issue := failed(c); return nil, issue }
	if err != nil {
		return failure()
	}
	defer func() { _ = os.RemoveAll(dir) }()
	driver := term
	switch term {
	case "caca":
		driver += " format ansi"
	case "lua":
		driver += " tikz"
	case "pdfcairo":
		driver += " size 5in,3in"
	}
	pair := term == "epslatex" || term == "cairolatex"
	cmd := "cd '" + dir + "'\nset term " + driver + "\n"
	if term == "emf" {
		cmd += "set output 'plot.emf'\n"
	}
	if pair {
		cmd += "set output 'plot.tex'\n"
	}
	cmd += line + "\nunset output\nset print 'bounds'\nprint GPVAL_TERM_XMAX,GPVAL_TERM_YMAX,GPVAL_DATA_Y_MIN,GPVAL_DATA_Y_MAX\nunset print\n"
	if strings.Contains(line, "splot ") {
		cmd = strings.ReplaceAll(cmd, "GPVAL_DATA_Y_", "GPVAL_DATA_Z_")
	}
	if save {
		cmd += "save 'session.gp'\n"
	}
	if os.WriteFile(dir+"/input.gp", []byte(cmd), 0o600) != nil {
		return failure()
	}
	p.OutputLimit = 8 << 20
	p.Args = []string{"-d", dir + "/input.gp"}
	end, issue := wrap.Exec(ctx, c, p)
	if issue != nil {
		return nil, issue
	}
	if end.Exit != 0 {
		if undefined.Match(end.Stderr) {
			return nil, bad(c)
		}
		out := end.Failed()
		return nil, &out
	}
	bounds, err := os.ReadFile(dir + "/bounds")
	fields := strings.Fields(string(bounds))
	if err != nil || len(fields) != 4 {
		return failure()
	}
	for i, f := range fields {
		v, e := strconv.ParseFloat(f, 64)
		if e != nil || !numeric(f) || i < 2 && v <= 0 {
			return failure()
		}
	}
	content = end.Stdout
	if term == "emf" {
		content, err = os.ReadFile(dir + "/plot.emf")
		if err != nil {
			return failure()
		}
	}
	switch {
	case save:
		// Session files include environment and terminal settings. Keep only the
		// checked definitions and the plot confirmed by the saved command.
		session, e := os.ReadFile(dir + "/session.gp")
		parts := strings.Split(line, "\n")
		if e != nil || !bytes.Contains(session, []byte("\n"+parts[len(parts)-1]+"\n")) {
			return failure()
		}
		content = []byte(strings.TrimSuffix(line, " notitle") + "\n")
	case pair:
		content, err = archive(dir, term)
		if err != nil {
			return failure()
		}
	default:
		if !verified(term, content) {
			return failure()
		}
	}
	return content, nil
}

func archive(dir, term string) ([]byte, error) {
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	ext := "eps"
	if term == "cairolatex" {
		ext = "pdf"
	}
	for _, name := range []string{"plot.tex", "plot." + ext} {
		data, e := os.ReadFile(dir + "/" + name)
		if e != nil || len(data) < 100 {
			return nil, os.ErrInvalid
		}
		if name == "plot.tex" && !bytes.Contains(data, []byte("includegraphics")) || name == "plot.pdf" && !verified("pdfcairo", data) || name == "plot.eps" && !verified("postscript", data) {
			return nil, os.ErrInvalid
		}
		w, e := z.Create(name)
		if e != nil {
			return nil, e
		}
		if _, e = w.Write(data); e != nil {
			return nil, e
		}
	}
	err := z.Close()
	return buf.Bytes(), err
}
