package pdftk

import (
	"strings"

	"github.com/pascalandy/nicely/providers/pdftk/client"
	"github.com/pascalandy/nicely/sdk/provider"
)

func verb(call provider.Call) string { return strings.TrimPrefix(call.Path, "pdftk ") }

func options(call provider.Call) client.Rewrite {
	return client.Rewrite{
		Compress: on(call, "compress"), Uncompress: on(call, "uncompress"), Flatten: on(call, "flatten"),
		Appearances: on(call, "need-appearances"), DropXFA: on(call, "drop-xfa"), DropXMP: on(call, "drop-xmp"),
	}
}

func rewrite(c *client.Client, call provider.Call, t client.Target) (reply, error) {
	d, err := c.Rewrite(t, call.Args[0], options(call))
	return ofDocument(d, fields{
		"compressed_streams": d.Compressed, "fields": d.Fields, "xfa": d.XFA, "xmp": d.XMP, "need_appearances": d.Appearance,
	}), err
}

func assemble(c *client.Client, call provider.Call, t client.Target) (reply, error) {
	d, err := c.Assemble(t, verb(call), call.Args[1:], call.Lists["range"], call.Flags["keep-id"])
	return ofDocument(d, fields{"inputs": len(call.Args) - 1}), err
}

func rotate(c *client.Client, call provider.Call, t client.Target) (reply, error) {
	d, err := c.Rotate(t, call.Args[0], call.Args[2:])
	return ofDocument(d, fields{"rotated_pages": d.Changed}), err
}

func overlay(c *client.Client, call provider.Call, t client.Target) (reply, error) {
	d, err := c.Overlay(t, verb(call), call.Args[0], call.Args[1], on(call, "each-page"))
	return ofDocument(d, fields{"layer_pages": d.Forms}), err
}

func encrypt(c *client.Client, call provider.Call, t client.Target) (reply, error) {
	strength := call.Flags["strength"]
	if strength == "" {
		strength = "aes128"
	}
	d, err := c.Encrypt(t, call.Args[0], client.Protection{
		Strength: strength, OwnerFile: call.Flags["owner-password-file"], UserFile: call.Flags["user-password-file"], Allow: call.Lists["allow"],
	})
	return ofDocument(d, fields{"revision": d.Revision, "permissions": d.Permissions}), err
}

func decrypt(c *client.Client, call provider.Call, t client.Target) (reply, error) {
	d, err := c.Decrypt(t, call.Args[0], call.Flags["password-file"])
	return ofDocument(d, fields{}), err
}

func fillForm(c *client.Client, call provider.Call, t client.Target) (reply, error) {
	d, err := c.FillForm(t, call.Args[0], call.Args[1], client.Fill{Rewrite: options(call), Font: call.Flags["replacement-font"]})
	return ofDocument(d, fields{
		"fields": d.Fields, "changed_fields": d.Changed, "embedded_fonts": d.Fonts, "xfa": d.XFA, "need_appearances": d.Appearance,
	}), err
}

func updateInfo(c *client.Client, call provider.Call, t client.Target) (reply, error) {
	d, err := c.UpdateInfo(t, call.Args[0], call.Args[1], on(call, "entities"))
	return ofDocument(d, fields{"changed_parts": d.Changed}), err
}

func attach(c *client.Client, call provider.Call, t client.Target) (reply, error) {
	d, err := c.Attach(t, call.Args[0], call.Args[2:], call.Flags["page"], call.Flags["relation"])
	return ofDocument(d, fields{"attachments": d.Attached}), err
}

func exportInfo(c *client.Client, call provider.Call, t client.Target) (reply, error) {
	saved, report, err := c.ExportInfo(t, call.Args[0], on(call, "entities"))
	return reply{saved, len(report.Pages), fields{"restricted_input": report.Restricted, "bookmark_count": len(report.Bookmarks)}}, err
}

func generateFDF(c *client.Client, call provider.Call, t client.Target) (reply, error) {
	saved, form, err := c.ExportForm(t, call.Args[0])
	return reply{saved, form.Pages, fields{"restricted_input": form.Restricted, "fields": len(form.Fields)}}, err
}
