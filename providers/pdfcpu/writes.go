package pdfcpu

import "github.com/pascalandy/nicely/providers/pdfcpu/client"

func tiles(command string) handler {
	return func(r request) (answer, error) {
		e, count := r.edit(), 0
		if command == "ndown" {
			count = number(r.Args[2])
		} else {
			e.Layout = r.Args[2]
		}
		return r.folder(r.client.Tiles(e, command, count))
	}
}

func unpack(command string) handler {
	return func(r request) (answer, error) {
		return r.folder(r.client.ExtractFiles(r.target(r.Args[1]), r.Args[0], command, r.Args[2:]))
	}
}

func split(r request) (answer, error) {
	req := client.SplitRequest{Target: r.target(r.Args[1]), Source: r.Args[0], Span: 1, Bookmarks: r.on("bookmarks")}
	if text, given := r.Flags["span"]; given {
		req.Span = number(text)
	}
	for _, text := range r.Lists["before"] {
		req.Before = append(req.Before, number(text))
	}
	return r.folder(r.client.Split(req))
}

// writes holds the commands that fill a folder, write JSON, or have no single source PDF.
var writes = map[string]handler{
	"merge": func(r request) (answer, error) {
		return r.file(r.client.Merge(r.target(r.Args[0]), r.Args[1:], r.on("zip"), r.on("divider")))
	},
	"import": func(r request) (answer, error) {
		return r.file(r.client.Import(r.target(r.Args[0]), r.Args[1:], r.Flags["layout"]))
	},
	"create": func(r request) (answer, error) {
		return r.file(r.client.Create(r.target(r.Args[1]), r.Args[0]))
	},
	"split":  split,
	"cut":    tiles("cut"),
	"ndown":  tiles("ndown"),
	"poster": tiles("poster"),
	"extract": func(r request) (answer, error) {
		return r.folder(r.client.Extract(r.edit(), r.Flags["mode"]))
	},
	"attachments extract": unpack("attachments"),
	"portfolio extract":   unpack("portfolio"),
	"form multifill": func(r request) (answer, error) {
		return r.folder(r.client.MultiFill(r.target(r.Args[2]), r.Args[0], r.Args[1], r.on("merge")))
	},
	"form export": func(r request) (answer, error) {
		return r.file(r.client.ExportForm(r.edit()))
	},
	"bookmarks export": func(r request) (answer, error) {
		return r.file(r.client.ExportBookmarks(r.edit()))
	},
}
