package pdfcpu

import "github.com/pascalandy/nicely/providers/pdfcpu/client"

// change runs a method of the client that takes one edit.
func change(run func(*client.Client, client.Edit) (client.Written, error)) handler {
	return func(r request) (answer, error) { return r.file(run(r.client, r.edit())) }
}

// shaped runs a method whose third argument is a layout.
func shaped(run func(*client.Client, client.Edit) (client.Written, error)) handler {
	return func(r request) (answer, error) {
		e := r.edit()
		e.Layout = r.Args[2]
		return r.file(run(r.client, e))
	}
}

// named runs a method that takes the arguments after the output, such as keywords.
func named(run func(*client.Client, client.Edit, []string) (client.Written, error)) handler {
	return func(r request) (answer, error) { return r.file(run(r.client, r.edit(), r.Args[2:])) }
}

func sheets(command string) handler {
	return func(r request) (answer, error) {
		numbers := make([]int, 0, 2)
		for _, text := range r.Args[2:] {
			numbers = append(numbers, number(text))
		}
		return r.file(r.client.Sheets(r.edit(), command, numbers...))
	}
}

func mark(command string, update bool) handler {
	return func(r request) (answer, error) {
		m := client.Mark{Edit: r.edit(), Text: r.Flags["text"], Image: r.Flags["image"], PDF: r.Flags["pdf"], Update: update}
		return r.file(r.client.AddMark(m, command))
	}
}

func unmark(command string) handler {
	return func(r request) (answer, error) { return r.file(r.client.RemoveMarks(r.edit(), command)) }
}

func attach(command string) handler {
	return func(r request) (answer, error) { return r.file(r.client.Attach(r.edit(), command, r.Args[2:])) }
}

func detach(command string) handler {
	return func(r request) (answer, error) { return r.file(r.client.Detach(r.edit(), command, r.Args[2:])) }
}

func form(verb string) handler {
	return func(r request) (answer, error) {
		return r.file(r.client.ChangeForm(r.edit(), verb, r.Args[2:]))
	}
}

func set(command string) handler {
	return func(r request) (answer, error) { return r.file(r.client.Set(r.edit(), command, r.Args[2])) }
}

func reset(command string) handler {
	return func(r request) (answer, error) { return r.file(r.client.Set(r.edit(), command, "")) }
}

func (r request) passwords() client.Passwords {
	return client.Passwords{Owner: r.Flags["owner-password-file"], User: r.Flags["user-password-file"], New: r.Flags["new-password-file"]}
}

func (r request) permissions() string {
	if value, given := r.Flags["permissions"]; given {
		return value
	}
	return "none"
}

func password(ofOwner bool) handler {
	return func(r request) (answer, error) {
		return r.file(r.client.ChangePassword(r.edit(), r.passwords(), ofOwner))
	}
}

// edits holds the commands whose arguments start with a source PDF and a new PDF.
var edits = map[string]handler{
	"optimize": change((*client.Client).Optimize),
	"trim":     change((*client.Client).Trim),
	"collect":  change((*client.Client).Collect),
	"pages insert": func(r request) (answer, error) {
		return r.file(r.client.InsertPages(r.edit(), r.on("after")))
	},
	"pages remove": change((*client.Client).RemovePages),
	"rotate": func(r request) (answer, error) {
		return r.file(r.client.Rotate(r.edit(), number(r.Args[2])))
	},
	"resize":           shaped((*client.Client).Resize),
	"zoom":             shaped((*client.Client).Zoom),
	"crop":             shaped((*client.Client).Crop),
	"boxes add":        shaped((*client.Client).AddBoxes),
	"boxes remove":     shaped((*client.Client).RemoveBoxes),
	"nup":              sheets("nup"),
	"grid":             sheets("grid"),
	"booklet":          sheets("booklet"),
	"stamp add":        mark("stamp", false),
	"stamp update":     mark("stamp", true),
	"stamp remove":     unmark("stamp"),
	"watermark add":    mark("watermark", false),
	"watermark update": mark("watermark", true),
	"watermark remove": unmark("watermark"),
	"images update": func(r request) (answer, error) {
		return r.file(r.client.UpdateImage(r.edit(), r.Args[2], number(r.Flags["object"])))
	},
	"attachments add":    attach("attachments"),
	"attachments remove": detach("attachments"),
	"portfolio add":      attach("portfolio"),
	"portfolio remove":   detach("portfolio"),
	"bookmarks import": func(r request) (answer, error) {
		return r.file(r.client.ImportBookmarks(r.edit(), r.Args[2], r.on("replace")))
	},
	"bookmarks remove":   change((*client.Client).RemoveBookmarks),
	"annotations remove": named((*client.Client).RemoveAnnotations),
	"keywords add":       named((*client.Client).AddKeywords),
	"keywords remove":    named((*client.Client).RemoveKeywords),
	"properties add":     named((*client.Client).AddProperties),
	"properties remove":  named((*client.Client).RemoveProperties),
	"form fill": func(r request) (answer, error) {
		return r.file(r.client.FillForm(r.edit(), r.Args[2]))
	},
	"form lock":        form("lock"),
	"form unlock":      form("unlock"),
	"form reset":       form("reset"),
	"form remove":      form("remove"),
	"pagelayout set":   set("pagelayout"),
	"pagelayout reset": reset("pagelayout"),
	"pagemode set":     set("pagemode"),
	"pagemode reset":   reset("pagemode"),
	"viewerpref set": func(r request) (answer, error) {
		return r.file(r.client.SetPreferences(r.edit(), r.Args[2]))
	},
	"viewerpref reset": change((*client.Client).ResetPreferences),
	"encrypt": func(r request) (answer, error) {
		return r.file(r.client.Encrypt(r.edit(), r.passwords(), r.permissions()))
	},
	"decrypt": func(r request) (answer, error) {
		return r.file(r.client.Decrypt(r.edit(), r.Flags["password-file"]))
	},
	"changeupw": password(false),
	"changeopw": password(true),
	"permissions set": func(r request) (answer, error) {
		return r.file(r.client.SetPermissions(r.edit(), r.passwords(), r.permissions()))
	},
	"signatures remove": change((*client.Client).RemoveSignatures),
}
