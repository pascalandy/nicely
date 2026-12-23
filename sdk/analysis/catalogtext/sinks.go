package catalogtext

import "go/types"

// SinkKind describes what a display sink expects from a string or map value.
type SinkKind uint8

const (
	SinkNone SinkKind = iota
	// SinkHumanText refuses any hardcoded literal or const with letters, and raw err.Error().
	SinkHumanText
	// SinkHint refuses hardcoded prose and raw err.Error(), but allows CLI commands.
	SinkHint
	// SinkTemplateData checks map values passed into Printer.T or Printer.N.
	SinkTemplateData
	// SinkHumanWrite refuses hardcoded prose and raw err.Error() written to human streams.
	SinkHumanWrite
)

const (
	contractPkg = "github.com/pascalandy/nicely/sdk/contract"
	i18nPkg     = "github.com/pascalandy/nicely/sdk/i18n"
	providerPkg = "github.com/pascalandy/nicely/sdk/provider"
	commandPkg  = "github.com/pascalandy/nicely/sdk/command"
	tuiPkg      = "github.com/pascalandy/nicely/sdk/tui"
	cobraPkg    = "github.com/spf13/cobra"
	pflagPkg    = "github.com/spf13/pflag"
)

type structFieldKey struct {
	pkg   string
	typ   string
	field string
}

// primitiveFieldSinks maps SDK and Cobra struct fields to their sink kinds.
var primitiveFieldSinks = map[structFieldKey]SinkKind{
	{contractPkg, "Problem", "Message"}:      SinkHumanText,
	{contractPkg, "Problem", "Hint"}:         SinkHint,
	{contractPkg, "RuleError", "Data"}:       SinkTemplateData,
	{providerPkg, "PendingCheck", "Message"}: SinkHumanText,
	{tuiPkg, "Confirmation", "Question"}:     SinkHumanText,
	{tuiPkg, "Confirmation", "Choices"}:      SinkHumanText,
	{tuiPkg, "Confirmation", "Yes"}:          SinkHumanText,
	{tuiPkg, "Fact", "Label"}:                SinkHumanText,
	{tuiPkg, "Fact", "Value"}:                SinkHumanWrite,
	{tuiPkg, "Entry", "Summary"}:             SinkHumanText,
	{tuiPkg, "Section", "Title"}:             SinkHumanText,
	{tuiPkg, "HelpPage", "Summary"}:          SinkHumanText,
	{tuiPkg, "HelpPage", "Note"}:             SinkHumanText,
	{tuiPkg, "HelpPage", "UsageTitle"}:       SinkHumanText,
	{tuiPkg, "HelpPage", "ExamplesTitle"}:    SinkHumanText,
	{tuiPkg, "Check", "Label"}:               SinkHumanText,
	{tuiPkg, "Check", "Message"}:             SinkHumanText,
	{tuiPkg, "Check", "Hint"}:                SinkHint,
	{tuiPkg, "Keys", "Enter"}:                SinkHumanText,
	{tuiPkg, "Keys", "Esc"}:                  SinkHumanText,
	{tuiPkg, "Keys", "Submit"}:               SinkHumanText,
	{tuiPkg, "Keys", "Up"}:                   SinkHumanText,
	{tuiPkg, "Keys", "Down"}:                 SinkHumanText,
	{tuiPkg, "Keys", "Filter"}:               SinkHumanText,
	{tuiPkg, "Keys", "SetFilter"}:            SinkHumanText,
	{tuiPkg, "Keys", "ClearFilter"}:          SinkHumanText,
	{tuiPkg, "Keys", "Complete"}:             SinkHumanText,
	{tuiPkg, "Masked", "Title"}:              SinkHumanText,
	{tuiPkg, "Masked", "Description"}:        SinkHumanText,
	{tuiPkg, "Text", "Title"}:                SinkHumanText,
	{tuiPkg, "Text", "Description"}:          SinkHumanText,
	{tuiPkg, "Choice", "Title"}:              SinkHumanText,
	{tuiPkg, "Choice", "Description"}:        SinkHumanText,
	{tuiPkg, "Choice", "Number"}:             SinkHumanText,
	{tuiPkg, "Option", "Label"}:              SinkHumanText,
	{cobraPkg, "Command", "Short"}:           SinkHumanText,
	{cobraPkg, "Command", "Long"}:            SinkHumanText,
	{cobraPkg, "Group", "Title"}:             SinkHumanText,
}

func fieldSinkKind(t types.Type, field string) SinkKind {
	tn := namedTypeObj(t)
	if tn == nil || tn.Pkg() == nil {
		return SinkNone
	}
	return primitiveFieldSinks[structFieldKey{tn.Pkg().Path(), tn.Name(), field}]
}
