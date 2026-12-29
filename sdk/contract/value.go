package contract

import (
	"math/big"
	"slices"
)

// ValueViolation identifies the constraint that rejected a command-line word.
type ValueViolation int

const (
	ValueOK ValueViolation = iota
	WrongType
	NotListed
	BelowMinimum
	AboveMaximum
)

// Violation checks the argument's type, choices and bounds in order.
func (a Arg) Violation(word string) ValueViolation {
	return violation(word, a.ArgType(), a.Values, a.Minimum, a.Maximum)
}

// Violation checks the flag's type, choices and bounds in order.
func (f Flag) Violation(word string) ValueViolation {
	return violation(word, f.FlagType(), f.Values, f.Minimum, f.Maximum)
}

func violation(word string, t Type, values []string, minimum, maximum any) ValueViolation {
	value, ok := t.read(word)
	if !ok {
		return WrongType
	}
	if len(values) > 0 && !slices.Contains(values, word) {
		return NotListed
	}
	return boundsViolation(value, minimum, maximum)
}

func boundsViolation(value, minimum, maximum any) ValueViolation {
	if minimum != nil && numeric(value).Cmp(numeric(minimum)) < 0 {
		return BelowMinimum
	}
	if maximum != nil && numeric(value).Cmp(numeric(maximum)) > 0 {
		return AboveMaximum
	}
	return ValueOK
}

// Keep all 64 integer bits when comparing an integer with a floating-point bound.
func numeric(value any) *big.Float {
	switch n := value.(type) {
	case int64:
		return new(big.Float).SetInt64(n)
	case int:
		return new(big.Float).SetInt64(int64(n))
	default:
		return big.NewFloat(value.(float64))
	}
}
