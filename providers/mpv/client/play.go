package client

import (
	"context"
	"errors"
	"fmt"
	"io"
)

type PlayReq struct {
	Inputs              []string
	Stdin               bool
	StdinReader         io.Reader
	Playlist            string
	PlaylistStart       *int
	LoadUnsafePlaylists bool
	ScopePlaylist       bool
	KeepOpen            string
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
	Force               bool
	Tracks              TrackOpts
	Range               RangeOpts
	Filters             FilterOpts
	RawVideo            RawVideoOpts
	Common              CommonOpts
}

type PlayItemResult struct {
	Input              string `json:"input"`
	OK                 bool   `json:"-"`
	ErrorCode          string `json:"-"`
	VideoOutput        string `json:"video_output,omitempty"`
	AudioOutput        string `json:"audio_output,omitempty"`
	VideoWidth         int    `json:"video_width,omitempty"`
	VideoHeight        int    `json:"video_height,omitempty"`
	PixelFormat        string `json:"pixel_format,omitempty"`
	AudioSampleRate    int    `json:"audio_sample_rate,omitempty"`
	SelectedVideoTrack int    `json:"selected_video_track,omitempty"`
	SelectedAudioTrack int    `json:"selected_audio_track,omitempty"`
	SelectedSubTrack   int    `json:"selected_sub_track,omitempty"`
}

type PlayResult struct {
	Played             bool             `json:"played"`
	Inputs             []string         `json:"inputs"`
	Playlist           string           `json:"playlist,omitempty"`
	VideoOutput        string           `json:"video_output,omitempty"`
	AudioOutput        string           `json:"audio_output,omitempty"`
	VideoWidth         int              `json:"video_width,omitempty"`
	VideoHeight        int              `json:"video_height,omitempty"`
	PixelFormat        string           `json:"pixel_format,omitempty"`
	AudioSampleRate    int              `json:"audio_sample_rate,omitempty"`
	SelectedVideoTrack int              `json:"selected_video_track,omitempty"`
	SelectedAudioTrack int              `json:"selected_audio_track,omitempty"`
	SelectedSubTrack   int              `json:"selected_sub_track,omitempty"`
	Fullscreen         bool             `json:"fullscreen"`
	Items              []PlayItemResult `json:"-"`
}

func ValidatePlayReq(req PlayReq) ([]string, string, string, error) {
	if len(req.Inputs) == 0 && req.Playlist == "" && !req.Stdin {
		return nil, "", "", missing("input")
	}
	if req.Stdin && (len(req.Inputs) > 0 || req.Playlist != "") {
		return nil, "", "", &UsageError{Name: "stdin", HintKey: "stdin_input", Reason: "stdin cannot be combined with file inputs or a playlist"}
	}
	for _, in := range req.Inputs {
		if err := ValidateInputPath(in, "input"); err != nil {
			return nil, "", "", err
		}
	}
	if req.Playlist != "" {
		if err := ValidateInputFile(req.Playlist, "playlist"); err != nil {
			return nil, "", "", err
		}
	}
	if req.ScopePlaylist && req.Playlist == "" {
		return nil, "", "", &UsageError{Name: "scope-playlist", HintKey: "scope_playlist", Reason: "scope-playlist requires --playlist"}
	}
	if req.PlaylistStart != nil && (*req.PlaylistStart < 0 || *req.PlaylistStart > 2147483647) {
		return nil, "", "", rangeError("playlist-start", 0, 2147483647)
	}
	if err := validateChoice("keep-open", req.KeepOpen, []string{"no", "yes", "always"}); err != nil {
		return nil, "", "", err
	}
	if req.IPCServer != "" {
		if err := ValidateIPCServer(req.IPCServer, "ipc-server"); err != nil {
			return nil, "", "", err
		}
	}
	vo, ao := req.VideoOutput, req.AudioOutput
	if req.Headless {
		if vo == "" {
			vo = "null"
		}
		if ao == "" {
			ao = "null"
		}
	}
	if err := validateChoice("video-output", vo, validVideoOutputs); err != nil {
		return nil, "", "", err
	}
	if err := validateChoice("audio-output", ao, validAudioOutputs); err != nil {
		return nil, "", "", err
	}
	if err := validateChoice("profile", req.Profile, validProfiles); err != nil {
		return nil, "", "", err
	}
	if err := validateChoice("hwdec", req.Hwdec, validHwdecs); err != nil {
		return nil, "", "", err
	}
	if req.NoAudio && req.NoVideo {
		return nil, "", "", &UsageError{Name: "no-video", HintKey: "no_streams", Reason: "cannot disable both audio and video"}
	}

	args := HeadlessBaseArgs()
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
	if req.KeepOpen != "" {
		args = append(args, "--keep-open="+req.KeepOpen)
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
	if req.PlaylistStart != nil {
		args = append(args, fmt.Sprintf("--playlist-start=%d", *req.PlaylistStart))
	}
	for _, build := range []func() ([]string, error){
		func() ([]string, error) { return BuildCommonArgs(req.Common) },
		func() ([]string, error) { return BuildTrackArgs(req.Tracks) },
		func() ([]string, error) { return BuildRangeArgs(req.Range) },
		func() ([]string, error) { return BuildFilterArgs(req.Filters) },
		func() ([]string, error) { return BuildRawVideoArgs(req.RawVideo) },
	} {
		extra, err := build()
		if err != nil {
			return nil, "", "", err
		}
		args = append(args, extra...)
	}
	if req.Playlist != "" {
		if req.ScopePlaylist {
			args = append(args, "--{", "--playlist="+req.Playlist)
			if req.LoadUnsafePlaylists {
				args = append(args, "--load-unsafe-playlists")
			}
			args = append(args, "--}")
		} else {
			args = append(args, "--playlist="+req.Playlist)
			if req.LoadUnsafePlaylists {
				args = append(args, "--load-unsafe-playlists")
			}
		}
	}
	return args, vo, ao, nil
}

func (c *Client) Play(ctx context.Context, req PlayReq) (PlayResult, error) {
	args, vo, ao, err := ValidatePlayReq(req)
	if err != nil {
		return PlayResult{}, err
	}
	if req.IPCServer != "" && !req.Force && IPCServerExists(req.IPCServer) {
		return PlayResult{}, &OverwriteConflictError{Path: req.IPCServer, Reason: "ipc socket already exists"}
	}

	inputLabel := req.Playlist
	if req.Stdin {
		inputLabel = "-"
		args = append(args, "-")
	} else if len(req.Inputs) > 0 {
		inputLabel = req.Inputs[0]
		args = append(args, "--")
		for _, in := range req.Inputs {
			args = append(args, FileArg(in))
		}
	}

	var raw rawResult
	if req.Stdin {
		reader := req.StdinReader
		if reader == nil && c.call != nil {
			reader = c.call.Stdin
		}
		if reader == nil {
			return PlayResult{}, &UsageError{Name: "stdin", HintKey: "stdin_input", Reason: "stdin stream is required"}
		}
		raw, err = c.invokeWithStdin(ctx, inputLabel, reader, modePlay, smallOutput, playTimeout, args...)
	} else {
		raw, err = c.invoke(ctx, inputLabel, modePlay, smallOutput, playTimeout, args...)
	}

	var partial *PartialPlaybackError
	if err != nil && !errors.As(err, &partial) {
		return PlayResult{}, err
	}

	res := buildPlayResult(req, vo, ao, raw.stdout, err == nil)
	return res, err
}
