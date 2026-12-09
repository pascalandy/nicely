// Package contract holds the agent contract that every command shares: exit
// codes, the error registry, answers and their verdict, modes, and command
// declarations. docs/north-star/contract.md is the source of truth.
//
// A change to a machine-readable value or a stored format adds a consumer
// case to compat_test.go that proves the promised meaning holds, as
// Compatibility in contract.md asks.
package contract

import (
	"slices"
	"strings"
)

// ExitCode is the process exit status of an invocation.
type ExitCode int

const (
	ExitOK          ExitCode = 0
	ExitRuntime     ExitCode = 1
	ExitUsage       ExitCode = 2
	ExitTemporary   ExitCode = 75
	ExitHuman       ExitCode = 78
	ExitInterrupted ExitCode = 130
	ExitTerminated  ExitCode = 143
)

// Code is a stable machine identifier of an error or a warning.
type Code string

const (
	UsageInvalid         Code = "USAGE_INVALID"
	ConfirmationRequired Code = "CONFIRMATION_REQUIRED"
	ConfigInvalid        Code = "CONFIG_INVALID"
	ProviderInvalid      Code = "EXTENSION_INVALID"
	TerminalRequired     Code = "TERMINAL_REQUIRED"
	Runtime              Code = "RUNTIME"
	Temporary            Code = "TEMPORARY"
	Interrupted          Code = "INTERRUPTED"
	Terminated           Code = "TERMINATED"
	NotFound             Code = "NOT_FOUND"
	PrereqMissing        Code = "PREREQ_MISSING"
	CheckTimeout         Code = "CHECK_TIMEOUT"
	KeyringUnavailable   Code = "KEYRING_UNAVAILABLE"
	AuthMissing          Code = "AUTH_MISSING"
	KeyNotGranted        Code = "KEY_NOT_GRANTED"
	// AuthRejected is a key that a service refused, such as Deepgram
	// answering 401.
	AuthRejected Code = "AUTH_REJECTED"
	// CreditExhausted is a call that a service refused after it accepted
	// the key, such as Deepgram answering 402. The account or project has
	// not enough credit for it, and a human adds credit.
	CreditExhausted Code = "CREDIT_EXHAUSTED"
	// CapabilityUnsupported is a mode or a protocol that the selected
	// program cannot enforce, such as a harness that cannot turn tools off.
	CapabilityUnsupported Code = "CAPABILITY_UNSUPPORTED"
	// ResumeUnsafe is a run that cannot safely continue, because its
	// evidence is missing, changed, uncertain, or unsupported.
	ResumeUnsafe Code = "RESUME_UNSAFE"

	ConfigUnknownKey   Code = "CONFIG_UNKNOWN_KEY"
	ConfigDefaultsUsed Code = "CONFIG_DEFAULTS_USED"
	KeyringEnvOnly     Code = "KEYRING_ENV_ONLY"
	GrantUnused        Code = "GRANT_UNUSED"
)

type codeExit struct {
	code Code
	exit ExitCode
}

// errorCodes lists the error codes from the most cautious to the least, which
// is the order in which they compete to lead an answer. Each maps to one exit.
var errorCodes = []codeExit{
	{Interrupted, ExitInterrupted},
	{Terminated, ExitTerminated},
	{ResumeUnsafe, ExitRuntime},
	{Runtime, ExitRuntime},
	{ConfigInvalid, ExitHuman},
	{ProviderInvalid, ExitHuman},
	{TerminalRequired, ExitHuman},
	{PrereqMissing, ExitHuman},
	{CheckTimeout, ExitHuman},
	{CapabilityUnsupported, ExitHuman},
	{KeyringUnavailable, ExitHuman},
	{AuthMissing, ExitHuman},
	{KeyNotGranted, ExitHuman},
	{AuthRejected, ExitHuman},
	{CreditExhausted, ExitHuman},
	{UsageInvalid, ExitUsage},
	{ConfirmationRequired, ExitUsage},
	{NotFound, ExitUsage},
	{Temporary, ExitTemporary},
}

var warningCodes = []Code{ConfigUnknownKey, ConfigDefaultsUsed, KeyringEnvOnly, GrantUnused}

// Known reports whether e is one of the exit codes of the contract.
func (e ExitCode) Known() bool {
	return e == ExitOK || slices.ContainsFunc(errorCodes, func(c codeExit) bool { return c.exit == e })
}

// Exit returns the exit code that one of core's error codes maps to, and
// false for any other code.
func (c Code) Exit() (ExitCode, bool) { return Core.exit(c) }

// IsWarning reports whether c is one of core's warning codes.
func (c Code) IsWarning() bool { return Core.isWarning(c) }

// Registry holds the codes that an answer may use, as Error codes in
// contract.md defines: core's, and those of the provider that answers.
// Its error codes compete to lead in its order.
type Registry struct {
	errors   []codeExit
	warnings []Code
	// prefix admits every warning of a provider, such as HELLO_.
	prefix string
}

// Core is the registry of core's own commands.
var Core = Registry{errors: errorCodes, warnings: warningCodes}

// Registry returns the registry of the provider that the manifest
// declares, ordered as Output in contract.md defines. Each own code comes
// after core's codes of its exit, except for exit 1, where the own codes
// come before RUNTIME. Own warnings use the slug's uppercase prefix with
// hyphens replaced by underscores.
func (m Manifest) Registry() Registry {
	own := func(exit ExitCode) []codeExit {
		var codes []codeExit
		for _, e := range m.Errors {
			if e.Exit == exit {
				codes = append(codes, codeExit{e.Code, e.Exit})
			}
		}
		return codes
	}
	r := Registry{warnings: slices.Clone(warningCodes), prefix: m.codePrefix()}
	for _, d := range m.DeclaredCodes {
		if d.Warning {
			r.warnings = append(r.warnings, d.Code)
		}
	}
	for i, e := range errorCodes {
		if e.code == Runtime {
			r.errors = append(r.errors, own(ExitRuntime)...)
		}
		r.errors = append(r.errors, e)
		if last := i+1 == len(errorCodes) || errorCodes[i+1].exit != e.exit; last && e.exit != ExitRuntime {
			r.errors = append(r.errors, own(e.exit)...)
		}
	}
	return r
}

// Codes returns the error codes of the registry, in the order in which
// they compete to lead, then its warning codes. A warning that only the
// slug's prefix admits has no entry.
func (r Registry) Codes() []Code {
	var codes []Code
	for _, e := range r.errors {
		codes = append(codes, e.code)
	}
	return append(codes, r.warnings...)
}

// Exit returns the exit code that an error code maps to, and whether the
// registry holds it.
func (r Registry) Exit(c Code) (ExitCode, bool) { return r.exit(c) }

// IsWarning reports whether c is a warning code of the registry.
func (r Registry) IsWarning(c Code) bool { return r.isWarning(c) }

func (r Registry) exit(c Code) (ExitCode, bool) {
	for _, e := range r.errors {
		if e.code == c {
			return e.exit, true
		}
	}
	return 0, false
}

func (r Registry) isWarning(c Code) bool {
	return slices.Contains(r.warnings, c) || r.prefix != "" && strings.HasPrefix(string(c), r.prefix)
}

// rank orders error codes for the lead; a lower rank is more cautious.
func (r Registry) rank(c Code) int {
	for i, e := range r.errors {
		if e.code == c {
			return i
		}
	}
	return len(r.errors)
}
