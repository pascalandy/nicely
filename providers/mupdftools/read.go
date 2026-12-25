package mupdftools

import (
	"context"
	"fmt"
	"strings"

	"github.com/pascalandy/nicely/providers/mupdftools/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

// listed answers with a list under its key, and prints one line per item.
func listed[T any](call provider.Call, path, key string, items []T, err error, line func(T) string, more fields) contract.Outcome {
	if err != nil {
		return failed(call, err)
	}
	for _, item := range items {
		provider.PrintLine(call, line(item))
	}
	provider.PrintLine(call, call.Printer.N("mupdftools.text.count", len(items), fields{"Input": provider.Display(path)}))
	data := fields{"input": path, key: items, "count": len(items)}
	for name, value := range more {
		data[name] = value
	}
	return contract.Outcome{Data: data}
}

func listPages(ctx context.Context, call provider.Call) contract.Outcome {
	in := input{Call: call}
	items, err := newClient().ListPages(ctx, call, in.arg(0), call.Flags["pages"])
	inherited := 0
	for _, p := range items {
		for _, b := range p.Boxes {
			if b.Inherited {
				inherited++
			}
		}
	}
	return listed(call, in.arg(0), "pages", items, err, func(p client.Page) string {
		var boxes []string
		for _, b := range p.Boxes {
			boxes = append(boxes, fmt.Sprintf("%s %g %g %g %g", b.Name, b.Left, b.Bottom, b.Right, b.Top))
		}
		return fmt.Sprintf("%d\t%d\t%s", p.Page, p.Rotate, strings.Join(boxes, "\t"))
	}, fields{"inherited_boxes": inherited})
}

func listResources(ctx context.Context, call provider.Call) contract.Outcome {
	in := input{Call: call}
	items, err := newClient().ListResources(ctx, call, in.arg(0), call.Flags["pages"])
	more := fields{"fonts": 0, "images": 0}
	for _, r := range items {
		if name := r.Kind + "s"; more[name] != nil {
			more[name] = more[name].(int) + 1
		}
	}
	return listed(call, in.arg(0), "resources", items, err, func(r client.Resource) string {
		return fmt.Sprintf("%d\t%s\t%d\t%s", r.Page, r.Kind, r.Object, provider.Display(r.Detail))
	}, more)
}

func listLayers(ctx context.Context, call provider.Call) contract.Outcome {
	in := input{Call: call}
	items, err := newClient().ListLayers(ctx, call, in.arg(0))
	visible := 0
	for _, l := range items {
		if l.Visible {
			visible++
		}
	}
	return listed(call, in.arg(0), "layers", items, err, func(l client.Layer) string {
		return fmt.Sprintf("%d\t%t\t%s", l.Number, l.Visible, provider.Display(l.Name))
	}, fields{"visible": visible})
}

func search(ctx context.Context, call provider.Call) contract.Outcome {
	in := input{Call: call}
	items, err := newClient().Search(ctx, call, in.arg(0), in.arg(1), in.on("fixed"), in.on("ignore-case"))
	return listed(call, in.arg(1), "matches", items, err, func(m client.Match) string {
		return fmt.Sprintf("%d\t%s", m.Page, provider.Display(m.Text))
	}, fields{"found": len(items) > 0})
}

func checkSignatures(ctx context.Context, call provider.Call) contract.Outcome {
	in := input{Call: call}
	items, err := newClient().CheckSignatures(ctx, call, in.arg(0))
	signed, intact, trusted := 0, len(items) > 0, len(items) > 0
	for _, s := range items {
		if s.Signed {
			signed++
		}
		intact, trusted = intact && s.Intact, trusted && s.Trusted
	}
	return listed(call, in.arg(0), "signatures", items, err, func(s client.Signature) string {
		return fmt.Sprintf("%d\t%s\t%s", s.Object, provider.Display(s.Signer), provider.Display(s.Detail))
	}, fields{"signed": signed, "all_intact": intact, "all_trusted": trusted})
}

func fingerprintPages(ctx context.Context, call provider.Call) contract.Outcome {
	in := input{Call: call}
	items, err := newClient().FingerprintPages(ctx, call, in.arg(0), call.Flags["pages"])
	color := 0
	for _, p := range items {
		if p.Color {
			color++
		}
	}
	return listed(call, in.arg(0), "pages", items, err, func(p client.Fingerprint) string {
		return fmt.Sprintf("%d\t%t\t%s", p.Page, p.Color, p.MD5)
	}, fields{"color_pages": color})
}

// shown answers with a text of the file. Its escapes stay visible, because the file is not trusted.
func shown(call provider.Call, path, text string, err error, more fields) contract.Outcome {
	if err != nil {
		return failed(call, err)
	}
	lines := 0
	if text != "" {
		rows := strings.Split(strings.TrimRight(text, "\n"), "\n")
		lines = len(rows)
		for _, row := range rows {
			provider.PrintLine(call, printable(row))
		}
	} else {
		provider.PrintLine(call, call.Printer.N("mupdftools.text.count", 0, fields{"Input": provider.Display(path)}))
	}
	data := fields{"input": path, "text": text, "lines": lines}
	for name, value := range more {
		data[name] = value
	}
	return contract.Outcome{Data: data}
}

// printable replaces each control character but the tab, so that a file cannot drive the terminal.
func printable(row string) string {
	return strings.Map(func(r rune) rune {
		if r != '\t' && (r < ' ' || r >= 0x7f && r < 0xa0) {
			return '.'
		}
		return r
	}, row)
}

func showObject(ctx context.Context, call provider.Call) contract.Outcome {
	in := input{Call: call}
	text, err := newClient().ShowObject(ctx, call, in.arg(0), in.arg(1))
	return shown(call, in.arg(0), text, err, fields{"object": in.arg(1)})
}

func showPart(ctx context.Context, call provider.Call) contract.Outcome {
	in := input{Call: call}
	text, err := newClient().ShowPart(ctx, call, in.arg(0), in.arg(1))
	return shown(call, in.arg(0), text, err, fields{"part": in.arg(1), "present": text != ""})
}
