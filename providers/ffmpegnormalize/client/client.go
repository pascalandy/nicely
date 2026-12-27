// Package client prepares and runs bounded local normalization requests.
package client

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

var (
	ErrInvalid   = errors.New("invalid audio request")
	errMalformed = errors.New("invalid normalization result")
)

type Failure struct{ Outcome contract.Outcome }

func (*Failure) Error() string { return "program failed" }

type Request struct {
	Levels        *Levels
	Mode, Setting string
	Inputs        []string
	Output        platform.FileOutput
	Occupied      bool
}

func Prepare(mode string, args []string, flags map[string]string) (Request, error) {
	r := Request{Levels: &Levels{}, Mode: mode, Setting: "-23"}
	if len(args) < 2 {
		return r, ErrInvalid
	}
	r.Inputs = args[:1]
	r.Output.Path = args[1]
	ext := ".wav"
	switch mode {
	case "peak", "rms":
		if s := flags["level"]; s != "" {
			v, err := strconv.Atoi(s)
			if err != nil || v < -99 || v > 0 {
				return r, ErrInvalid
			}
			r.Setting = strconv.Itoa(v)
		}
	case "preset":
		r.Setting = flags["name"]
		if r.Setting == "" {
			r.Setting = "podcast"
		}
		if !slices.Contains([]string{"podcast", "broadcast", "audiobook", "music", "night-mode", "streaming-video"}, r.Setting) {
			return r, ErrInvalid
		}
	case "album":
		if len(args) < 3 {
			return r, ErrInvalid
		}
		ext = ".zip"
		r.Output.Path = args[0]
		r.Inputs = args[1:]
		r.Setting = "-3"
	case "replaygain":
		ext = ".mp3"
		r.Setting = "track"
		if !strings.EqualFold(filepath.Ext(args[0]), ext) {
			return r, ErrInvalid
		}
	case "ebu", "plan":
	default:
		return r, ErrInvalid
	}
	if !strings.EqualFold(filepath.Ext(r.Output.Path), ext) {
		return r, ErrInvalid
	}
	for _, in := range r.Inputs {
		if platform.CheckRegularInput(in) != nil || platform.CheckDistinctPaths(in, r.Output.Path) != nil {
			return r, ErrInvalid
		}
	}
	err := r.Output.Check()
	if errors.Is(err, fs.ErrExist) {
		r.Occupied = true
		r.Output.Replace = flags["force"] == "true"
	} else if err != nil {
		return r, ErrInvalid
	}
	return r, nil
}

func (r Request) Check(ctx context.Context, c provider.Call, m []byte) *contract.Outcome {
	for _, name := range []string{"ffmpeg-normalize", "ffmpeg"} {
		if _, problem := wrap.Check(ctx, c, wrap.Program{Name: name, Manifest: m}); problem != nil {
			return problem
		}
	}
	return nil
}

type session struct {
	context.Context
	call     provider.Call
	manifest []byte
	home     string
}

func (s session) exec(name string, args ...string) (wrap.Ended, error) {
	end, problem := wrap.Exec(s.Context, s.call, wrap.Program{
		Name: name, Manifest: s.manifest, Args: args,
		Env: map[string]string{"HOME": s.home, "XDG_CONFIG_HOME": s.home, "FFMPEG_PATH": "ffmpeg", "LC_ALL": "C"},
	})
	if problem != nil {
		return end, &Failure{*problem}
	}
	if end.Exit != 0 {
		// sources/probes.txt records the corrupt-input diagnostic.
		if name == "ffmpeg-normalize" && bytes.Contains(end.Stderr, []byte("Invalid or corrupted media file:")) {
			return end, ErrInvalid
		}
		return end, &Failure{end.Failed()}
	}
	return end, nil
}

func (r Request) Run(ctx context.Context, c provider.Call, m []byte) error {
	home, err := os.MkdirTemp("", "normalize-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(home) }()
	s := session{ctx, c, m, home}
	if r.Mode == "plan" {
		end, err := s.exec("ffmpeg-normalize", platform.FileArg(r.Inputs[0]), "--dry-run", "-o", home+"/plan.wav")
		if err != nil {
			return err
		}
		if !bytes.Contains(end.Stderr, []byte("Dry run used")) {
			return errMalformed
		}
		return nil
	}
	return s.publish(r)
}

func (s session) normalize(r Request, inputs, outputs []string) error {
	args := []string{}
	for _, in := range inputs {
		args = append(args, platform.FileArg(in))
	}
	switch r.Mode {
	case "album":
		args = append(args, "--batch", "-nt", "peak", "-t", r.Setting)
	case "peak", "rms":
		args = append(args, "-nt", r.Mode, "-t", r.Setting)
	case "preset":
		args = append(args, "--preset", r.Setting)
	case "replaygain":
		args = append(args, "--replaygain")
	}
	args = append(args, "--print-stats", "-o")
	end, err := s.exec("ffmpeg-normalize", append(args, outputs...)...)
	if err != nil {
		return err
	}
	var rows []struct {
		Status string
		Input  string `json:"input_file"`
	}
	if json.Unmarshal(end.Stdout, &rows) != nil || len(rows) < len(inputs) {
		return errMalformed
	}
	for _, row := range rows {
		if row.Status != "normalized" || row.Input == "" {
			return errMalformed
		}
	}
	return nil
}
