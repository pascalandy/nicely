package client

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"slices"
	"strconv"
	"strings"
)

type GlobalLimits struct {
	NoDefaultLimits               bool
	MaxStreamFilters              *int
	ParserMaxContainerSize        *int64
	ParserMaxContainerSizeDamaged *int64
	ParserMaxErrors               *int
	ParserMaxNesting              *int
}

type CommonOpts struct {
	PasswordFile             string
	PasswordMode             string
	PasswordAsHex            bool
	SuppressPasswordRecovery bool
	SuppressRecovery         bool
	IgnoreXrefStreams        bool
	AllowWeakCrypto          bool
	KeepFilesOpen            string
	KeepFilesOpenThreshold   *int
	DeterministicID          bool
	StaticID                 bool
	ReportMemoryUsage        bool
	NoWarn                   bool
	WarningExit0             bool
	Progress                 bool
	Verbose                  bool
	Global                   *GlobalLimits
}

func BuildGlobalArgs(g *GlobalLimits) ([]string, error) {
	if g == nil {
		return nil, nil
	}
	args := flag(nil, "no-default-limits", g.NoDefaultLimits)
	for _, option := range []struct {
		name  string
		value *int
	}{
		{"max-stream-filters", g.MaxStreamFilters},
		{"parser-max-errors", g.ParserMaxErrors},
		{"parser-max-nesting", g.ParserMaxNesting},
	} {
		var err error
		args, err = nonNegativeArg(args, option.name, option.value)
		if err != nil {
			return nil, err
		}
	}
	for _, option := range []struct {
		name  string
		value *int64
	}{
		{"parser-max-container-size", g.ParserMaxContainerSize},
		{"parser-max-container-size-damaged", g.ParserMaxContainerSizeDamaged},
	} {
		if option.value == nil {
			continue
		}
		if *option.value < 0 {
			return nil, nonNegativeError(option.name)
		}
		args = valueArg(args, option.name, strconv.FormatInt(*option.value, 10))
	}
	if len(args) == 0 {
		return nil, nil
	}
	return append(append([]string{"--global"}, args...), "--"), nil
}

func BuildCommonArgs(opts CommonOpts) ([]string, error) {
	if err := validateOptionalChoice("password-mode", opts.PasswordMode, "auto", "bytes", "hex-bytes", "unicode"); err != nil {
		return nil, err
	}
	if err := ValidateYN("keep-files-open", opts.KeepFilesOpen); err != nil {
		return nil, err
	}
	args, err := BuildGlobalArgs(opts.Global)
	if err != nil {
		return nil, err
	}
	args, err = nonNegativeArg(args, "keep-files-open-threshold", opts.KeepFilesOpenThreshold)
	if err != nil {
		return nil, err
	}
	args = valueArg(args, "password-file", opts.PasswordFile)
	args = valueArg(args, "password-mode", opts.PasswordMode)
	args = valueArg(args, "keep-files-open", opts.KeepFilesOpen)
	args = flag(args, "password-is-hex-key", opts.PasswordAsHex)
	args = flag(args, "suppress-password-recovery", opts.SuppressPasswordRecovery)
	args = flag(args, "suppress-recovery", opts.SuppressRecovery)
	args = flag(args, "ignore-xref-streams", opts.IgnoreXrefStreams)
	args = flag(args, "allow-weak-crypto", opts.AllowWeakCrypto)
	args = flag(args, "deterministic-id", opts.DeterministicID)
	args = flag(args, "static-id", opts.StaticID)
	args = flag(args, "report-memory-usage", opts.ReportMemoryUsage)
	args = flag(args, "no-warn", opts.NoWarn)
	args = flag(args, "warning-exit-0", opts.WarningExit0)
	args = flag(args, "progress", opts.Progress)
	return flag(args, "verbose", opts.Verbose), nil
}

func ReadPasswordFile(path string) (string, error) {
	if err := ValidateInputFile(path, "password-file"); err != nil {
		return "", err
	}
	f, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return "", &FileNotFoundError{Path: path, Reason: fmt.Sprintf("password file %q does not exist", path)}
	}
	if err != nil {
		return "", unreadablePasswordFile(path)
	}
	defer func() { _ = f.Close() }()
	const limit = 64 * 1024
	line, err := bufio.NewReader(io.LimitReader(f, limit)).ReadString('\n')
	if err != nil && (!errors.Is(err, io.EOF) || len(line) == limit) {
		return "", unreadablePasswordFile(path)
	}
	return strings.TrimRight(line, "\r\n"), nil
}

func unreadablePasswordFile(path string) *UsageError {
	return &UsageError{Name: "password-file", Reason: fmt.Sprintf("cannot read password file %q", path), HintKey: "password_file"}
}

func ValidateBits(bits int) error {
	switch bits {
	case 40, 128, 256:
		return nil
	default:
		return choiceError("bits", "40", "128", "256")
	}
}

func ValidateCompressionLevel(n int) error {
	return validateRange("compression-level", n, 1, 9)
}

func ValidateJPEGQuality(n int) error {
	return validateRange("jpeg-quality", n, 0, 100)
}

func ValidateObjectStreams(v string) error {
	return validateChoice("object-streams", v, "preserve", "disable", "generate")
}

func ValidateStreamData(v string) error {
	return validateChoice("stream-data", v, "compress", "preserve", "uncompress")
}

func ValidateDecodeLevel(v string) error {
	return validateChoice("decode-level", v, "none", "generalized", "specialized", "all")
}

func ValidateFlattenAnnotations(v string) error {
	return validateChoice("flatten-annotations", v, "all", "print", "screen")
}

func ValidateRemoveUnref(v string) error {
	return validateChoice("remove-unreferenced-resources", v, "auto", "yes", "no")
}

func ValidateJSONStreamData(v string, allowFile bool) error {
	if allowFile {
		return validateChoice("json-stream-data", v, "none", "inline", "file")
	}
	return validateChoice("json-stream-data", v, "none", "inline")
}

func ValidateRotateSpec(spec string) error {
	angle, pages, hasPages := strings.Cut(spec, ":")
	if angle != "" && (angle[0] == '+' || angle[0] == '-') {
		angle = angle[1:]
	}
	if slices.Contains([]string{"0", "90", "180", "270"}, angle) && (!hasPages || strings.TrimSpace(pages) != "") {
		return nil
	}
	return &UsageError{
		Name: "rotate", Reason: "rotation needs an angle of 0, 90, 180, or 270 and an optional page range",
		HintKey: "rotate_spec", HintData: map[string]any{"Choices": []int{0, 90, 180, 270}},
	}
}

func ValidateMIMEType(value string) error {
	kind, subtype, separated := strings.Cut(value, "/")
	if !separated || kind == "" || subtype == "" || strings.IndexByte(subtype, '/') >= 0 ||
		strings.IndexFunc(value, func(r rune) bool { return r <= ' ' || r == 0x7f }) >= 0 {
		return &UsageError{Name: "mimetype", HintKey: "mimetype"}
	}
	return nil
}

func ValidateYN(name, v string) error {
	return validateOptionalChoice(name, v, "y", "n")
}

func validateOptionalChoice(name, value string, choices ...string) error {
	if value == "" {
		return nil
	}
	return validateChoice(name, value, choices...)
}

func validateChoice(name, value string, choices ...string) error {
	if slices.Contains(choices, value) {
		return nil
	}
	return choiceError(name, choices...)
}

func choiceError(name string, choices ...string) *UsageError {
	return &UsageError{
		Name: name, Reason: fmt.Sprintf("%s must be one of %s", name, strings.Join(choices, ", ")),
		HintKey: "choices", HintData: map[string]any{"Field": name, "Choices": choices},
	}
}

func validateRange(name string, value, low, high int) error {
	if value >= low && value <= high {
		return nil
	}
	return &UsageError{
		Name: name, Reason: fmt.Sprintf("%s must be in %d..%d", name, low, high),
		HintKey: "range", HintData: map[string]any{"Field": name, "Min": low, "Max": high},
	}
}

func nonNegativeError(name string) *UsageError {
	return &UsageError{
		Name: name, Reason: name + " must be non-negative",
		HintKey: "minimum", HintData: map[string]any{"Field": name, "Min": 0},
	}
}

func nonNegativeArg(args []string, name string, value *int) ([]string, error) {
	if value == nil {
		return args, nil
	}
	if *value < 0 {
		return nil, nonNegativeError(name)
	}
	return valueArg(args, name, strconv.Itoa(*value)), nil
}

func flag(args []string, name string, enabled bool) []string {
	if enabled {
		return append(args, "--"+name)
	}
	return args
}

func valueArg(args []string, name, value string) []string {
	if value == "" {
		return args
	}
	return append(args, "--"+name+"="+value)
}
