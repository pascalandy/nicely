package client

import (
	"context"
	"fmt"
	"strings"
)

type PlayReq struct {
	Inputs              []string
	Playlist            string
	PlaylistStart       *int
	LoadUnsafePlaylists bool
	Headless            bool
	VideoOutput         string
	AudioOutput         string
	Fullscreen          bool
	NoAudio             bool
	NoVideo             bool
	Title               string
	Profile             string
	Untimed             bool
	Hwdec               string
	HwdecCodecs         string
	IPCServer           string
	Tracks              TrackOpts
	Range               RangeOpts
	Filters             FilterOpts
	RawVideo            RawVideoOpts
	Common              CommonOpts
}

type PlayResult struct {
	Played      bool     `json:"played"`
	Inputs      []string `json:"inputs"`
	Playlist    string   `json:"playlist,omitempty"`
	VideoOutput string   `json:"video_output,omitempty"`
	AudioOutput string   `json:"audio_output,omitempty"`
	Fullscreen  bool     `json:"fullscreen"`
}

func (c *Client) Play(ctx context.Context, req PlayReq) (PlayResult, error) {
	if len(req.Inputs) == 0 && req.Playlist == "" {
		return PlayResult{}, missing("input")
	}
	for _, in := range req.Inputs {
		if err := ValidateInputPath(in, "input"); err != nil {
			return PlayResult{}, err
		}
	}
	if req.Playlist != "" {
		if err := ValidateInputFile(req.Playlist, "playlist"); err != nil {
			return PlayResult{}, err
		}
	}
	if req.PlaylistStart != nil && (*req.PlaylistStart < 0 || *req.PlaylistStart > 2147483647) {
		return PlayResult{}, rangeError("playlist-start", 0, 2147483647)
	}
	vo := req.VideoOutput
	ao := req.AudioOutput
	if req.Headless {
		if vo == "" {
			vo = "null"
		}
		if ao == "" {
			ao = "null"
		}
	}
	if err := validateChoice("video-output", vo, validVideoOutputs); err != nil {
		return PlayResult{}, err
	}
	if err := validateChoice("audio-output", ao, validAudioOutputs); err != nil {
		return PlayResult{}, err
	}
	if err := validateChoice("profile", req.Profile, validProfiles); err != nil {
		return PlayResult{}, err
	}
	if err := validateChoice("hwdec", req.Hwdec, validHwdecs); err != nil {
		return PlayResult{}, err
	}
	if req.NoAudio && req.NoVideo {
		return PlayResult{}, &UsageError{Name: "no-video", HintKey: "no_streams", Reason: "cannot disable both audio and video"}
	}

	args := headlessBaseArgs()
	if vo != "" && vo != "auto" {
		args = append(args, "--vo="+vo)
	}
	if ao != "" && ao != "auto" {
		args = append(args, "--ao="+ao)
	}
	if req.Fullscreen {
		args = append(args, "--fs")
	}
	if req.NoAudio {
		args = append(args, "--no-audio")
	}
	if req.NoVideo {
		args = append(args, "--no-video")
	}
	if req.Title != "" {
		args = append(args, "--title="+req.Title)
	}
	if req.Profile != "" {
		args = append(args, "--profile="+req.Profile)
	}
	if req.Untimed {
		args = append(args, "--untimed")
	}
	if req.Hwdec != "" {
		args = append(args, "--hwdec="+req.Hwdec)
	}
	if req.HwdecCodecs != "" {
		args = append(args, "--hwdec-codecs="+req.HwdecCodecs)
	}
	if req.IPCServer != "" {
		args = append(args, "--input-ipc-server="+req.IPCServer)
	}
	if req.Playlist != "" {
		args = append(args, "--playlist="+req.Playlist)
	}
	if req.PlaylistStart != nil {
		args = append(args, fmt.Sprintf("--playlist-start=%d", *req.PlaylistStart))
	}
	if req.LoadUnsafePlaylists {
		args = append(args, "--load-unsafe-playlists")
	}

	for _, build := range []func() ([]string, error){
		func() ([]string, error) { return buildCommonArgs(req.Common) },
		func() ([]string, error) { return buildTrackArgs(req.Tracks) },
		func() ([]string, error) { return buildRangeArgs(req.Range) },
		func() ([]string, error) { return buildFilterArgs(req.Filters) },
		func() ([]string, error) { return buildRawVideoArgs(req.RawVideo) },
	} {
		extra, err := build()
		if err != nil {
			return PlayResult{}, err
		}
		args = append(args, extra...)
	}

	inputLabel := req.Playlist
	if len(req.Inputs) > 0 {
		inputLabel = req.Inputs[0]
		args = append(args, "--")
		for _, in := range req.Inputs {
			args = append(args, FileArg(in))
		}
	}

	raw, err := c.invoke(ctx, inputLabel, modePlay, smallOutput, runTimeout, args...)
	if err != nil {
		return PlayResult{}, err
	}
	detectedVO, detectedAO := parseOutputDrivers(raw.stdout)
	if vo == "" {
		vo = detectedVO
	}
	if ao == "" {
		ao = detectedAO
	}
	inputs := req.Inputs
	if inputs == nil {
		inputs = []string{}
	}
	return PlayResult{
		Played:      true,
		Inputs:      inputs,
		Playlist:    req.Playlist,
		VideoOutput: vo,
		AudioOutput: ao,
		Fullscreen:  req.Fullscreen,
	}, nil
}

func parseOutputDrivers(stdout []byte) (string, string) {
	var vo, ao string
	for line := range strings.SplitSeq(string(stdout), "\n") {
		trimmed := strings.TrimSpace(line)
		if rest, ok := strings.CutPrefix(trimmed, "VO: ["); ok {
			if name, _, found := strings.Cut(rest, "]"); found {
				vo = name
			}
		}
		if rest, ok := strings.CutPrefix(trimmed, "AO: ["); ok {
			if name, _, found := strings.Cut(rest, "]"); found {
				ao = name
			}
		}
	}
	return vo, ao
}
