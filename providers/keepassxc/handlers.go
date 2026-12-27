package keepassxc

import "github.com/pascalandy/nicely/sdk/provider"

var handlers = map[string]provider.Handler{
	"keepassxc db-create":         handle,
	"keepassxc db-edit":           handle,
	"keepassxc db-info":           handle,
	"keepassxc ls":                handle,
	"keepassxc search":            handle,
	"keepassxc show":              handle,
	"keepassxc show-attachments":  handle,
	"keepassxc show-totp":         handle,
	"keepassxc add":               handle,
	"keepassxc edit":              handle,
	"keepassxc mv":                handle,
	"keepassxc mkdir":             handle,
	"keepassxc rm":                handle,
	"keepassxc rmdir":             handle,
	"keepassxc attachment-import": handle,
	"keepassxc attachment-export": handle,
	"keepassxc attachment-rm":     handle,
	"keepassxc merge":             handle,
	"keepassxc merge-preview":     handle,
	"keepassxc export-xml":        handle,
	"keepassxc export-csv":        handle,
	"keepassxc export-html":       handle,
	"keepassxc import":            handle,
	"keepassxc generate":          handle,
	"keepassxc diceware":          handle,
	"keepassxc estimate":          handle,
}
