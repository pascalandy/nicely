package client

import (
	"strconv"
	"strings"
)

func buildPlayResult(req PlayReq, vo, ao string, stdout []byte, allOK bool) PlayResult {
	defaultInput := ""
	if req.Stdin {
		defaultInput = "-"
	} else if len(req.Inputs) > 0 && req.Playlist == "" {
		defaultInput = req.Inputs[0]
	}
	items := parsePlayItems(stdout, defaultInput)
	inputs := req.Inputs
	if req.Stdin {
		inputs = []string{"-"}
	} else if inputs == nil {
		inputs = []string{}
	}
	if len(items) == 0 && allOK {
		for _, in := range inputs {
			items = append(items, PlayItemResult{Input: in, OK: true})
		}
	}
	res := PlayResult{
		Played:     allOK,
		Inputs:     inputs,
		Playlist:   req.Playlist,
		Fullscreen: req.Fullscreen,
		Items:      items,
	}
	for _, it := range items {
		if !it.OK {
			continue
		}
		if res.VideoOutput == "" && it.VideoOutput != "" {
			res.VideoOutput = it.VideoOutput
		}
		if res.AudioOutput == "" && it.AudioOutput != "" {
			res.AudioOutput = it.AudioOutput
		}
		if res.VideoWidth == 0 && it.VideoWidth > 0 {
			res.VideoWidth = it.VideoWidth
			res.VideoHeight = it.VideoHeight
			res.PixelFormat = it.PixelFormat
		}
		if res.AudioSampleRate == 0 && it.AudioSampleRate > 0 {
			res.AudioSampleRate = it.AudioSampleRate
		}
		if res.SelectedVideoTrack == 0 && it.SelectedVideoTrack > 0 {
			res.SelectedVideoTrack = it.SelectedVideoTrack
		}
		if res.SelectedAudioTrack == 0 && it.SelectedAudioTrack > 0 {
			res.SelectedAudioTrack = it.SelectedAudioTrack
		}
		if res.SelectedSubTrack == 0 && it.SelectedSubTrack > 0 {
			res.SelectedSubTrack = it.SelectedSubTrack
		}
	}
	if res.VideoOutput == "" && !req.NoVideo && allOK {
		res.VideoOutput = vo
	}
	if res.AudioOutput == "" && !req.NoAudio && allOK {
		res.AudioOutput = ao
	}
	return res
}

func parsePlayItems(stdout []byte, defaultInput string) []PlayItemResult {
	var items []PlayItemResult
	cur := -1
	for line := range strings.SplitSeq(string(stdout), "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		if target, ok := strings.CutPrefix(trimmed, "Playing: "); ok {
			items = append(items, PlayItemResult{Input: strings.TrimSpace(target), OK: true})
			cur = len(items) - 1
			continue
		}
		if cur < 0 {
			if defaultInput == "" {
				continue
			}
			items = append(items, PlayItemResult{Input: defaultInput, OK: true})
			cur = 0
		}
		it := &items[cur]
		parsePlayLine(it, trimmed)
	}
	return items
}

func parsePlayLine(it *PlayItemResult, trimmed string) {
	if rest, ok := strings.CutPrefix(trimmed, "VO: ["); ok {
		if name, tail, found := strings.Cut(rest, "]"); found {
			it.VideoOutput = name
			fields := strings.Fields(tail)
			if len(fields) >= 1 {
				if wStr, hStr, ok := strings.Cut(fields[0], "x"); ok {
					if w, err := strconv.Atoi(wStr); err == nil && w > 0 {
						if h, err := strconv.Atoi(hStr); err == nil && h > 0 {
							it.VideoWidth, it.VideoHeight = w, h
						}
					}
				}
			}
			if len(fields) >= 2 {
				it.PixelFormat = fields[1]
			}
		}
		return
	}
	if rest, ok := strings.CutPrefix(trimmed, "AO: ["); ok {
		if name, tail, found := strings.Cut(rest, "]"); found {
			it.AudioOutput = name
			fields := strings.Fields(tail)
			if len(fields) >= 1 {
				if hzStr, ok := strings.CutSuffix(fields[0], "Hz"); ok {
					if hz, err := strconv.Atoi(hzStr); err == nil && hz > 0 {
						it.AudioSampleRate = hz
					}
				}
			}
		}
		return
	}
	if rest, ok := strings.CutPrefix(trimmed, "● "); ok {
		parseSelectedTrack(it, rest)
		return
	}
	if _, ok := strings.CutPrefix(trimmed, "[file] Cannot open file "); ok {
		it.OK = false
		it.ErrorCode = CodeFileNotFound
		return
	}
	if _, ok := strings.CutPrefix(trimmed, "Failed to open "); ok {
		it.OK = false
		if it.ErrorCode == "" {
			it.ErrorCode = CodeInvalidMedia
		}
		return
	}
	if trimmed == "Failed to recognize file format." {
		it.OK = false
		it.ErrorCode = CodeInvalidMedia
		return
	}
	if _, ok := strings.CutPrefix(trimmed, "No protocol handler found to open URL "); ok {
		it.OK = false
		it.ErrorCode = CodeInvalidMedia
	}
}

func parseSelectedTrack(it *PlayItemResult, rest string) {
	fields := strings.Fields(rest)
	if len(fields) < 2 {
		return
	}
	kind := fields[0]
	for _, f := range fields[1:] {
		if num, ok := strings.CutPrefix(f, "--vid="); ok && kind == "Video" {
			if n, err := strconv.Atoi(num); err == nil {
				it.SelectedVideoTrack = n
			}
		} else if num, ok := strings.CutPrefix(f, "--aid="); ok && kind == "Audio" {
			if n, err := strconv.Atoi(num); err == nil {
				it.SelectedAudioTrack = n
			}
		} else if num, ok := strings.CutPrefix(f, "--sid="); ok && kind == "Subs" {
			if n, err := strconv.Atoi(num); err == nil {
				it.SelectedSubTrack = n
			}
		}
	}
}
