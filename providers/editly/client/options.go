package client

import (
	"math"
	"strconv"
	"strings"
	"time"
)

const (
	DefaultOutputPath = "./editly-out.mp4"
	DefaultTimeout    = 5 * time.Minute
	MaxTimeout        = 30 * time.Minute
)

// CommonOpts holds shared editly rendering options across compose and render.
type CommonOpts struct {
	TransitionName      string
	TransitionDuration  *float64
	ClipDuration        *float64
	Width               *int
	Height              *int
	FPS                 *float64
	FontPath            string
	AudioFilePath       string
	LoopAudio           bool
	KeepSourceAudio     bool
	OutputVolume        string
	AllowRemoteRequests bool
	Fast                bool
	Verbose             bool
	Timeout             time.Duration
}

// ComposeReq builds a video or GIF from positional clips.
type ComposeReq struct {
	Clips  []string
	Output string
	Common CommonOpts
}

// RenderReq builds a video or GIF from a JSON or JSON5 edit spec file.
type RenderReq struct {
	SpecPath string
	Output   string
	Common   CommonOpts
}

// RenderResult describes the produced video or GIF artifact.
type RenderResult struct {
	Output       string   `json:"output"`
	Format       string   `json:"format"`
	Width        int      `json:"width"`
	Height       int      `json:"height"`
	FPS          float64  `json:"fps"`
	SizeBytes    int64    `json:"size_bytes"`
	Fast         bool     `json:"fast"`
	VerboseLines []string `json:"verbose_lines,omitempty"`
}

// ValidateCommonOpts validates shared tuning flags before dry-run or execution.
func ValidateCommonOpts(opts CommonOpts) error {
	if opts.Width != nil && *opts.Width <= 0 {
		return &UsageError{Name: "width", HintKey: "positive_integer", Reason: "width must be a positive integer"}
	}
	if opts.Height != nil && *opts.Height <= 0 {
		return &UsageError{Name: "height", HintKey: "positive_integer", Reason: "height must be a positive integer"}
	}
	if opts.FPS != nil && (math.IsNaN(*opts.FPS) || math.IsInf(*opts.FPS, 0) || *opts.FPS <= 0) {
		return &UsageError{Name: "fps", HintKey: "positive_number", Reason: "fps must be a positive number"}
	}
	if opts.ClipDuration != nil && (math.IsNaN(*opts.ClipDuration) || math.IsInf(*opts.ClipDuration, 0) || *opts.ClipDuration <= 0) {
		return &UsageError{Name: "clip-duration", HintKey: "positive_number", Reason: "clip-duration must be a positive number"}
	}
	if opts.TransitionDuration != nil && (math.IsNaN(*opts.TransitionDuration) || math.IsInf(*opts.TransitionDuration, 0) || *opts.TransitionDuration <= 0) {
		return &UsageError{Name: "transition-duration", HintKey: "transition_duration", Reason: "transition-duration must be greater than zero"}
	}
	if opts.TransitionName != "" {
		if err := validateTransitionName(opts.TransitionName); err != nil {
			return err
		}
	}
	if opts.OutputVolume != "" {
		if err := validateVolumeString(opts.OutputVolume, "output-volume"); err != nil {
			return err
		}
	}
	if opts.Timeout < 0 || opts.Timeout > MaxTimeout {
		return &UsageError{Name: "timeout", HintKey: "timeout", Reason: "timeout must be positive and at most 30m"}
	}
	if opts.FontPath != "" {
		if IsHTTPURL(opts.FontPath) {
			return &UsageError{Name: "font-path", HintKey: "regular", Reason: "font-path must be a local file"}
		}
		if err := ValidateInputFile(opts.FontPath, "font-path"); err != nil {
			return err
		}
	}
	if opts.AudioFilePath != "" {
		if IsHTTPURL(opts.AudioFilePath) {
			if !opts.AllowRemoteRequests {
				return &RemoteRequestsDeniedError{Target: opts.AudioFilePath, Reason: "remote audio URL requires --allow-remote-requests"}
			}
		} else if err := ValidateInputFile(opts.AudioFilePath, "audio-file-path"); err != nil {
			return err
		}
	}
	return nil
}

// BuildCommonArgs converts validated tuning options into editly CLI flags.
func BuildCommonArgs(opts CommonOpts, stagedOut string) ([]string, error) {
	if err := ValidateCommonOpts(opts); err != nil {
		return nil, err
	}
	var args []string
	if stagedOut != "" {
		args = append(args, "--out="+fileArg(stagedOut))
	}
	if opts.TransitionName != "" {
		args = append(args, "--transition-name="+opts.TransitionName)
	}
	if opts.TransitionDuration != nil {
		args = append(args, "--transition-duration="+strconv.FormatFloat(*opts.TransitionDuration, 'f', -1, 64))
	}
	if opts.ClipDuration != nil {
		args = append(args, "--clip-duration="+strconv.FormatFloat(*opts.ClipDuration, 'f', -1, 64))
	}
	if opts.Width != nil {
		args = append(args, "--width="+strconv.Itoa(*opts.Width))
	}
	if opts.Height != nil {
		args = append(args, "--height="+strconv.Itoa(*opts.Height))
	}
	if opts.FPS != nil {
		args = append(args, "--fps="+strconv.FormatFloat(*opts.FPS, 'f', -1, 64))
	}
	if opts.FontPath != "" {
		args = append(args, "--font-path="+fileArg(opts.FontPath))
	}
	if opts.AudioFilePath != "" {
		audioArg := opts.AudioFilePath
		if !IsHTTPURL(audioArg) {
			audioArg = fileArg(audioArg)
		}
		args = append(args, "--audio-file-path="+audioArg)
	}
	if opts.LoopAudio {
		args = append(args, "--loop-audio")
	}
	if opts.KeepSourceAudio {
		args = append(args, "--keep-source-audio")
	}
	if opts.OutputVolume != "" {
		args = append(args, "--output-volume="+opts.OutputVolume)
	}
	if opts.AllowRemoteRequests {
		args = append(args, "--allow-remote-requests")
	}
	if opts.Fast {
		args = append(args, "--fast")
	}
	if opts.Verbose {
		args = append(args, "--verbose")
	}
	return args, nil
}

func (opts CommonOpts) needsSpecDefaults() bool {
	return opts.TransitionName != "" || opts.TransitionDuration != nil || opts.ClipDuration != nil || opts.FontPath != ""
}

func validateTransitionName(name string) error {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" || trimmed != name || strings.IndexByte(name, 0) >= 0 {
		return &UsageError{Name: "transition-name", HintKey: "transition_name", Reason: "transition-name must be a non-empty identifier"}
	}
	if _, dash := strings.CutPrefix(name, "-"); dash {
		return &UsageError{Name: "transition-name", HintKey: "transition_name", Reason: "transition-name cannot start with -"}
	}
	return nil
}

func validateVolumeString(value, field string) error {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" || trimmed != value {
		return &UsageError{Name: field, HintKey: "output_volume", Reason: field + " must be a number or dB value"}
	}
	numStr := value
	isDB := false
	if stripped, ok := strings.CutSuffix(strings.ToLower(value), "db"); ok {
		numStr = value[:len(stripped)]
		isDB = true
	}
	parsed, err := strconv.ParseFloat(numStr, 64)
	if err != nil || math.IsNaN(parsed) || math.IsInf(parsed, 0) {
		return &UsageError{Name: field, HintKey: "output_volume", Reason: field + " must be a valid number or dB value"}
	}
	if !isDB && parsed < 0 {
		return &UsageError{Name: field, HintKey: "output_volume", Reason: field + " must be non-negative"}
	}
	return nil
}

// ValidateComposeClips checks positional clip operands before dry-run or execution.
func ValidateComposeClips(clips []string, allowRemote bool) ([]string, []string, error) {
	if len(clips) == 0 {
		return nil, nil, &UsageError{Name: "clip", HintKey: "required", Reason: "at least one clip is required"}
	}
	if len(clips) == 1 && IsSpecFilename(clips[0]) {
		return nil, nil, &UsageError{Name: "clip", HintKey: "use_render", Reason: "pass JSON or JSON5 edit specs to ncly editly render"}
	}
	var localInputs, remoteInputs []string
	for _, clip := range clips {
		if clip == "" || strings.IndexByte(clip, 0) >= 0 {
			return nil, nil, &UsageError{Name: "clip", HintKey: "clip", Reason: "clip operand must be non-empty"}
		}
		if titleText, isTitle := IsTitleClip(clip); isTitle {
			if titleText == "" {
				return nil, nil, &UsageError{Name: "clip", HintKey: "title_text", Reason: "title clip text must not be empty"}
			}
			continue
		}
		if IsHTTPURL(clip) {
			if !allowRemote {
				return nil, nil, &RemoteRequestsDeniedError{Target: clip, Reason: "remote clip URL requires --allow-remote-requests"}
			}
			if !isRemoteImageURL(clip) {
				return nil, nil, &UsageError{Name: "clip", HintKey: "remote_image", Reason: "remote clip URL must end with jpg, jpeg, png, webp, gif, or svg"}
			}
			remoteInputs = append(remoteInputs, clip)
			continue
		}
		if err := ValidateInputFile(clip, "clip"); err != nil {
			return nil, nil, err
		}
		localInputs = append(localInputs, clip)
	}
	return localInputs, remoteInputs, nil
}

func isRemoteImageURL(url string) bool {
	lower := strings.ToLower(url)
	for _, ext := range []string{".jpg", ".jpeg", ".png", ".webp", ".gif", ".svg"} {
		if _, ok := strings.CutSuffix(lower, ext); ok {
			return true
		}
	}
	return false
}
