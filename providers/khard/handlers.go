package khard

import "github.com/pascalandy/nicely/sdk/provider"

var handlers = map[string]provider.Handler{
	"khard move":         handle,
	"khard remove":       handle,
	"khard list":         handle,
	"khard show":         handle,
	"khard pretty":       handle,
	"khard yaml":         handle,
	"khard export":       handle,
	"khard template":     handle,
	"khard birthdays":    handle,
	"khard email":        handle,
	"khard phone":        handle,
	"khard postaddress":  handle,
	"khard new":          handle,
	"khard copy":         handle,
	"khard addressbooks": handle,
	"khard filename":     handle,
}
