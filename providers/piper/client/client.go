// Package client runs local Piper speech synthesis.
package client

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

type Request struct {
	Voice, Input, Output string
	File, Lines, Dry     bool
}

var (
	ErrVoice    = errors.New("voice unavailable")
	ErrInput    = errors.New("invalid text")
	ErrOccupied = errors.New("output unavailable")
	ErrInvalid  = errors.New("invalid WAV")
	ErrIdentity = errors.New("wrong piper")
	banner      = regexp.MustCompile(`^piper [0-9]+\.[0-9]+\.[0-9]+\s*$`)
)

func Run(ctx context.Context, call provider.Call, manifest []byte, r Request) (int, *contract.Outcome, error) {
	p := wrap.Program{Name: "piper", Manifest: manifest, Args: []string{"--version"}}
	if _, bad := wrap.Check(ctx, call, p); bad != nil {
		return 0, bad, nil
	}
	version, bad := wrap.Exec(ctx, call, p)
	if bad != nil {
		return 0, bad, nil
	}
	if version.Exit != 0 || !banner.Match(version.Stdout) {
		return 0, nil, ErrIdentity
	}
	config := r.Voice + ".json"
	if !strings.HasSuffix(r.Voice, ".onnx") || platform.CheckRegularInput(r.Voice) != nil || platform.CheckRegularInput(config) != nil {
		return 0, nil, ErrVoice
	}
	data, err := os.ReadFile(config)
	var cfg struct {
		Type string `json:"phoneme_type"`
	}
	// Piper's pinyin phonemizer can download g2pW on demand.
	if err != nil || json.Unmarshal(data, &cfg) != nil || cfg.Type == "pinyin" {
		return 0, nil, ErrVoice
	}
	text := r.Input
	if r.File {
		if platform.CheckRegularInput(r.Input) != nil {
			return 0, nil, ErrInput
		}
		b, err := os.ReadFile(r.Input)
		if err != nil {
			return 0, nil, ErrInput
		}
		text = string(b)
	}
	if !utf8.ValidString(text) || strings.ContainsRune(text, 0) || strings.TrimSpace(text) == "" {
		return 0, nil, ErrInput
	}
	count := 1
	if r.Lines {
		count = 0
		for line := range strings.SplitSeq(strings.ReplaceAll(text, "\r", "\n"), "\n") {
			if strings.TrimSpace(line) != "" {
				count++
			}
		}
	}
	out := platform.FileOutput{Path: r.Output}
	if out.Check() != nil || platform.CheckDistinctPaths(r.Voice, r.Output) != nil || platform.CheckDistinctPaths(config, r.Output) != nil || (r.File && platform.CheckDistinctPaths(r.Input, r.Output) != nil) {
		return 0, nil, ErrOccupied
	}
	if r.Dry {
		return count, nil, nil
	}
	dir, _ := filepath.Split(r.Output)
	if dir == "" {
		dir = "."
	}
	stage, err := os.MkdirTemp(dir, ".piper-*")
	if err != nil {
		return 0, nil, err
	}
	defer func() { _ = os.RemoveAll(stage) }()
	// Snapshot text so a changed source cannot invalidate the line count.
	input := filepath.Join(stage, "input.txt")
	if err = os.WriteFile(input, []byte(text), 0o600); err != nil {
		return 0, nil, err
	}
	p.Args = []string{"-m", platform.FileArg(r.Voice), "-i", platform.FileArg(input)}
	produce := func(path string) error {
		flag := "-f"
		if r.Lines {
			flag = "-d"
		}
		p.Args = append(p.Args, flag, platform.FileArg(path))
		ended, problem := wrap.Exec(ctx, call, p)
		bad = problem
		if bad != nil || ended.Exit != 0 {
			return ErrInvalid
		}
		return nil
	}
	if r.Lines {
		batch := filepath.Join(stage, "speech")
		if err = produce(batch); err == nil {
			err = number(batch, count)
		}
		if err == nil {
			err = ctx.Err()
		}
		if err == nil {
			err = publish(batch, r.Output)
		}
	} else {
		_, err = out.Publish(produce, verify)
	}
	if errors.Is(err, os.ErrExist) || errors.Is(err, platform.ErrOutputChanged) {
		err = ErrOccupied
	}
	return count, bad, err
}

// Piper 1.9.2 uses strictly increasing monotonic nanoseconds, even on a clock tie.
func number(dir string, count int) error {
	files, err := os.ReadDir(dir)
	if err != nil || len(files) != count {
		return ErrInvalid
	}
	stamps := make([]uint64, 0, count)
	for _, f := range files {
		n, err := strconv.ParseUint(strings.TrimSuffix(f.Name(), ".wav"), 10, 64)
		if err != nil || !f.Type().IsRegular() || fmt.Sprintf("%d.wav", n) != f.Name() {
			return ErrInvalid
		}
		stamps = append(stamps, n)
	}
	slices.Sort(stamps)
	for i, n := range stamps {
		path := filepath.Join(dir, fmt.Sprintf("%d.wav", n))
		f, err := os.Open(path)
		if err != nil {
			return err
		}
		err = verify(f)
		_ = f.Close()
		if err != nil {
			return err
		}
		// stagedreplace: Number the private WAV files before publishing the folder.
		if err = os.Rename(path, filepath.Join(dir, fmt.Sprintf("line-%06d.wav", i+1))); err != nil {
			return err
		}
	}
	return nil
}

// Piper writes a canonical 44-byte mono PCM header through Python wave.
func verify(r io.Reader) error {
	var h [44]byte
	if _, err := io.ReadFull(r, h[:]); err != nil {
		return ErrInvalid
	}
	u := binary.LittleEndian
	size := u.Uint32(h[40:])
	rate := u.Uint32(h[24:])
	if string(h[:4]) != "RIFF" || string(h[8:16]) != "WAVEfmt " || u.Uint32(h[16:]) != 16 || u.Uint16(h[20:]) != 1 || u.Uint16(h[22:]) != 1 || rate == 0 || u.Uint32(h[28:]) != 2*rate || u.Uint16(h[32:]) != 2 || u.Uint16(h[34:]) != 16 || string(h[36:40]) != "data" || size == 0 || size%2 != 0 || uint64(u.Uint32(h[4:])) != 36+uint64(size) {
		return ErrInvalid
	}
	n, err := io.Copy(io.Discard, r)
	if err != nil || n != int64(size) {
		return ErrInvalid
	}
	return nil
}
