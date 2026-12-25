package client

import (
	"context"
	"crypto/sha256"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strconv"

	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

// Request describes one change of tags. An empty Output changes the files in place.
type Request struct {
	Inputs        []string
	Output        string
	Options       Options
	Force, DryRun bool
}

// Written is one file whose tags changed.
type Written struct {
	Input, Output string
	Overwrite     bool
	Bytes         int64
	Level         Level
	// Removed counts the loudness tags that the input had.
	Removed int
	// APEGain reports ReplayGain values that stay in an APE tag of an MP3 file.
	APEGain bool
	// HeaderGain is the output gain that the header of an Opus input had, in dB.
	HeaderGain float64
}

// Change is the answer of a change of tags. Failed is the error of the file that follows Files.
// Stopped reports a signal before that file, so Files can be empty.
type Change struct {
	Files   []Written
	Album   Level
	Failed  error
	Stopped bool
}

// Tag measures files and writes their loudness tags. With Options.Album, it writes the album tags too.
func (c Client) Tag(ctx context.Context, call provider.Call, r Request) (Change, error) {
	return c.change(ctx, call, r, "i")
}

// Untag removes the loudness tags of one file.
func (c Client) Untag(ctx context.Context, call provider.Call, r Request) (Change, error) {
	r.Options = Options{Loudness: DefaultLoudness}
	return c.change(ctx, call, r, "d")
}

// job is one file on its way: the file of the user, its private copy, and what the copy must hold.
type job struct {
	Written
	out    platform.FileOutput
	before os.FileInfo
	// target is the file at another output when the command starts, or nil.
	target os.FileInfo
	old    media
	stage  string
	digest [sha256.Size]byte
}

func (c Client) change(ctx context.Context, call provider.Call, r Request, mode string) (Change, error) {
	var target os.FileInfo
	if r.Output != "" {
		target, _ = os.Lstat(r.Output)
	}
	read, err := c.prepare(ctx, call, r.Inputs, r.Options)
	if err != nil {
		return Change{}, err
	}
	jobs := make([]*job, 0, len(read))
	for i, input := range r.Inputs {
		j, err := plan(input, r, read[i])
		if err != nil {
			return Change{}, err
		}
		j.target = target
		jobs = append(jobs, j)
	}
	change := Change{}
	if r.DryRun {
		// The scan refuses what the write would refuse, such as audio that rsgain cannot decode.
		if mode == "i" {
			if _, err := c.measure(ctx, call, "s", r.Inputs, r.Inputs, r.Options); err != nil {
				return change, err
			}
		}
		for _, j := range jobs {
			change.Files = append(change.Files, j.Written)
		}
		return change, nil
	}
	dir, err := os.MkdirTemp("", "ncly-rsgain-")
	if err != nil {
		return change, err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	if change.Album, err = c.stage(ctx, call, r, mode, dir, jobs); err != nil {
		return change, err
	}
	for i, j := range jobs {
		if ctx.Err() != nil {
			// The SDK turns the end of ctx into the outcome of its signal.
			change.Stopped = true
			return change, nil
		}
		if j.Bytes, err = j.publish(); err != nil {
			err = pathError(j.Output, "output", err)
			if i == 0 {
				return Change{}, err
			}
			change.Failed = err
			return change, nil
		}
		change.Files = append(change.Files, j.Written)
	}
	return change, nil
}

// plan checks the destination of one file in both modes.
func plan(input string, r Request, old media) (*job, error) {
	j := &job{Written: Written{
		Input: input, Output: input, Overwrite: true, Removed: len(old.tags), APEGain: old.apeGain,
		HeaderGain: float64(old.headerGain) / 256,
	}, old: old}
	if r.Output != "" {
		if extension(r.Output) != extension(input) {
			return nil, &UsageError{"extension", "the copy has another file extension"}
		}
		if err := platform.CheckDistinctPaths(input, r.Output); err != nil {
			return nil, pathError(r.Output, "same", err)
		}
		_, err := os.Lstat(r.Output)
		j.Output, j.Overwrite = r.Output, err == nil
	}
	j.out = platform.FileOutput{Path: j.Output, Replace: r.Force}
	if err := j.out.Check(); err != nil {
		return nil, pathError(j.Output, "output", err)
	}
	return j, nil
}

// stage copies the files into a private folder, changes the copies in one run, and checks each copy.
func (c Client) stage(ctx context.Context, call provider.Call, r Request, mode, dir string, jobs []*job) (Level, error) {
	paths := make([]string, len(jobs))
	for i, j := range jobs {
		j.stage = filepath.Join(dir, strconv.Itoa(i+1)+extension(j.Input))
		paths[i] = j.stage
		var err error
		if j.before, err = os.Stat(j.Input); err == nil {
			err = copyFile(j.Input, j.stage)
		}
		if err != nil {
			return Level{}, pathError(j.Input, "input", err)
		}
		// The user can change the file after the first read, so read the private copy again.
		if j.old, err = inspect(j.stage); err != nil {
			return Level{}, pathError(j.Input, "input", err)
		}
		j.Removed = len(j.old.tags)
	}
	var scan Scan
	if mode == "i" {
		var err error
		if scan, err = c.measure(ctx, call, mode, paths, r.Inputs, r.Options); err != nil {
			return Level{}, err
		}
	} else if err := c.remove(ctx, call, paths[0], r.Inputs[0]); err != nil {
		return Level{}, err
	}
	for i, j := range jobs {
		want := map[string]string{}
		if mode == "i" {
			j.Level = scan.Tracks[i]
			want["REPLAYGAIN_TRACK_GAIN"], want["REPLAYGAIN_TRACK_PEAK"] = j.Level.gain, j.Level.peak
			if r.Options.Album {
				want["REPLAYGAIN_ALBUM_GAIN"], want["REPLAYGAIN_ALBUM_PEAK"] = scan.Album.gain, scan.Album.peak
			}
		}
		if err := j.check(want); err != nil {
			return Level{}, err
		}
	}
	return scan.Album, nil
}

func (c Client) remove(ctx context.Context, call provider.Call, path, name string) error {
	ended, problem := wrap.Exec(ctx, call, c.program(name, []string{"custom", "-s", "d", platform.FileArg(path)}))
	if problem != nil {
		return &OutcomeError{*problem}
	}
	if ended.Exit != 0 {
		return &OutcomeError{ended.Failed()}
	}
	return nil
}

// check reads the changed copy: the same audio data, and exactly the wanted loudness tags.
func (j *job) check(want map[string]string) error {
	b, err := os.ReadFile(j.stage)
	if err != nil {
		return err
	}
	j.digest = sha256.Sum256(b)
	got, err := parse(j.stage, b)
	if err != nil {
		return errors.New("rsgain left a damaged file: " + err.Error())
	}
	if got.sound != j.old.sound {
		return errors.New("rsgain changed the audio data")
	}
	if len(got.tags) != len(want) {
		return errors.New("rsgain left other loudness tags than the expected ones")
	}
	for name, value := range want {
		if values := got.tags[name]; len(values) != 1 || values[0] != value {
			return errors.New("the tag " + name + " differs from the measure")
		}
	}
	if len(want) > 0 && got.headerGain != 0 {
		return errors.New("rsgain kept the output gain of the Opus header")
	}
	return nil
}

// unchanged reports that a path still holds the same file with the same content.
func unchanged(path string, before os.FileInfo) bool {
	now, err := os.Lstat(path)
	if err != nil || before == nil {
		return before == nil && errors.Is(err, os.ErrNotExist)
	}
	return os.SameFile(now, before) && now.Size() == before.Size() && now.ModTime().Equal(before.ModTime()) && now.Mode() == before.Mode()
}

// publish puts the checked copy at its destination, unless another program changed the input or the output meanwhile.
func (j *job) publish() (int64, error) {
	return j.out.Publish(func(path string) error { return copyFile(j.stage, path) }, func(r io.Reader) error {
		h := sha256.New()
		if _, err := io.Copy(h, r); err != nil {
			return err
		}
		if [sha256.Size]byte(h.Sum(nil)) != j.digest {
			return errors.New("the copy differs from the checked file")
		}
		now, err := os.Stat(j.Input)
		if err != nil || !os.SameFile(now, j.before) || now.Size() != j.before.Size() || !now.ModTime().Equal(j.before.ModTime()) {
			return platform.ErrOutputChanged
		}
		if j.Output != j.Input && !unchanged(j.Output, j.target) {
			return platform.ErrOutputChanged
		}
		return nil
	})
}

func copyFile(from, to string) error {
	src, err := os.Open(from)
	if err != nil {
		return err
	}
	defer func() { _ = src.Close() }()
	dst, err := os.OpenFile(to, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, err = io.Copy(dst, src)
	return errors.Join(err, dst.Close())
}
