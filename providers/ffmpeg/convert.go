package ffmpeg

import "github.com/pascalandy/nicely/providers/ffmpeg/client"

func convertMedia(r *request) execution {
	in, out := r.setIO()
	extraIn := r.flag("extra-input")
	if extraIn != "" {
		r.needFile(extraIn, "extra-input")
	}
	presetFile := r.flag("preset-file")
	if presetFile != "" {
		r.needFile(presetFile, "preset-file")
	}
	target := r.flag("target")
	r.reject(client.ValidateTarget(target))
	bits := r.integer("bits-per-raw-sample")
	if bits != nil && *bits <= 0 {
		r.invalid("bits-per-raw-sample", "positive")
	}
	gop := r.integer("gop-size")
	if gop != nil && *gop <= 0 {
		r.invalid("gop-size", "positive")
	}
	bframes := r.integer("b-frames")
	if bframes != nil && *bframes < 0 {
		r.invalid("b-frames", "non_negative")
	}
	limit := r.int64Flag("limit-size")
	if limit != nil && *limit <= 0 {
		r.invalid("limit-size", "positive")
	}
	vstatsVer := r.integer("vstats-version")
	if vstatsVer != nil && *vstatsVer != 1 && *vstatsVer != 2 {
		r.invalid("vstats-version", "vstats_version")
	}
	vstatsFile := r.flag("vstats-file")
	encPre := r.flag("stats-enc-pre")
	encPost := r.flag("stats-enc-post")
	muxPre := r.flag("stats-mux-pre")
	r.addOutput(vstatsFile, "vstats-file")
	r.addOutput(encPre, "stats-enc-pre")
	r.addOutput(encPost, "stats-enc-post")
	r.addOutput(muxPre, "stats-mux-pre")

	req := client.ConvertReq{
		Input:              in,
		ExtraInput:         extraIn,
		Output:             out,
		Format:             r.flag("format"),
		InputFormat:        r.flag("input-format"),
		VideoCodec:         r.flag("video-codec"),
		AudioCodec:         r.flag("audio-codec"),
		SubtitleCodec:      r.flag("subtitle-codec"),
		VideoBitrate:       r.flag("video-bitrate"),
		AudioBitrate:       r.flag("audio-bitrate"),
		MinRate:            r.flag("min-rate"),
		MaxRate:            r.flag("max-rate"),
		BufSize:            r.flag("buf-size"),
		GOPSize:            gop,
		BFrames:            bframes,
		LMax:               r.flag("lmax"),
		Quality:            r.flag("quality"),
		Profile:            r.flag("profile"),
		PixelFormat:        r.flag("pixel-format"),
		BitsPerRawSample:   bits,
		Target:             target,
		LimitSize:          limit,
		Bitexact:           r.is("bitexact"),
		VideoFilter:        r.flag("video-filter"),
		AudioFilter:        r.flag("audio-filter"),
		Duration:           r.flag("duration"),
		Start:              r.flag("start"),
		ForceKeyFrames:     r.flag("force-key-frames"),
		RCOverride:         r.flag("rc-override"),
		IntraMatrix:        r.flag("intra-matrix"),
		InterMatrix:        r.flag("inter-matrix"),
		ChromaIntraMatrix:  r.flag("chroma-intra-matrix"),
		ReinitOpts:         r.flag("reinit-opts"),
		VStatsFile:         vstatsFile,
		VStatsVersion:      vstatsVer,
		StatsEncPre:        encPre,
		StatsEncPreFmt:     r.flag("stats-enc-pre-fmt"),
		StatsEncPost:       encPost,
		StatsEncPostFmt:    r.flag("stats-enc-post-fmt"),
		StatsMuxPre:        muxPre,
		StatsMuxPreFmt:     r.flag("stats-mux-pre-fmt"),
		PresetFile:         presetFile,
		PresetDir:          r.flag("preset-dir"),
		PresetName:         r.flag("preset"),
		VideoPresetName:    r.flag("video-preset"),
		AudioPresetName:    r.flag("audio-preset"),
		SubtitlePresetName: r.flag("subtitle-preset"),
		Common:             r.common,
	}
	return writing(r, (*client.Client).Convert, req)
}

func remuxMedia(r *request) execution {
	in, out := r.setIO()
	stripVideo := r.is("strip-video")
	stripAudio := r.is("strip-audio")
	stripSubs := r.is("strip-subtitles")
	stripData := r.is("strip-data")
	if stripVideo || stripAudio || stripSubs || stripData {
		r.change = "ffmpeg.confirm.strip"
	}
	req := client.RemuxReq{
		Input:           in,
		Output:          out,
		Format:          r.flag("format"),
		Maps:            r.list("map"),
		BitstreamFilter: r.flag("bsf"),
		VideoBSF:        r.flag("video-bsf"),
		AudioBSF:        r.flag("audio-bsf"),
		StreamTag:       r.flag("tag"),
		VideoTag:        r.flag("video-tag"),
		StripVideo:      stripVideo,
		StripAudio:      stripAudio,
		StripSubtitles:  stripSubs,
		StripData:       stripData,
		Common:          r.common,
	}
	return writing(r, (*client.Client).Remux, req)
}

func trimMedia(r *request) execution {
	in, out := r.setIO()
	req := client.TrimReq{
		Input:         in,
		Output:        out,
		Start:         r.flag("start"),
		StartEOF:      r.flag("start-eof"),
		End:           r.flag("end"),
		Duration:      r.flag("duration"),
		AccurateSeek:  r.optBool("accurate-seek"),
		SeekTimestamp: r.integer("seek-timestamp"),
		StreamCopy:    r.is("stream-copy"),
		VideoCodec:    r.flag("video-codec"),
		AudioCodec:    r.flag("audio-codec"),
		Common:        r.common,
	}
	return writing(r, (*client.Client).Trim, req)
}

func concatMedia(r *request) execution {
	out := r.setOutputOnly()
	inputs := r.list("input")
	if len(inputs) == 0 {
		r.invalid("input", "required")
	}
	for _, in := range inputs {
		r.needFile(in, "input")
	}
	loop := r.integer("stream-loop")
	if loop != nil && len(inputs) != 1 {
		r.invalid("stream-loop", "stream_loop")
	}
	req := client.ConcatReq{
		Inputs:     inputs,
		Output:     out,
		StreamLoop: loop,
		Duration:   r.flag("duration"),
		StreamCopy: r.is("stream-copy"),
		VideoCodec: r.flag("video-codec"),
		AudioCodec: r.flag("audio-codec"),
		Common:     r.common,
	}
	return writing(r, (*client.Client).Concat, req)
}

func muxMedia(r *request) execution {
	out := r.setOutputOnly()
	inputs := r.list("input")
	if len(inputs) == 0 {
		r.invalid("input", "required")
	}
	for _, in := range inputs {
		r.needFile(in, "input")
	}
	req := client.MuxReq{
		Inputs:              inputs,
		Output:              out,
		Format:              r.flag("format"),
		Maps:                r.list("map"),
		ISync:               r.integer("isync"),
		ITSOffset:           r.flag("its-offset"),
		ITSScale:            r.floatFlag("its-scale"),
		AudioPad:            r.is("audio-pad"),
		Shortest:            r.is("shortest"),
		ShortestBufDuration: r.floatFlag("shortest-buf-duration"),
		Programs:            r.list("program"),
		StreamGroups:        r.list("stream-group"),
		StreamIDs:           r.list("stream-id"),
		Dispositions:        r.list("disposition"),
		StreamCodecs:        r.list("stream-codec"),
		StreamBitrates:      r.list("stream-bitrate"),
		StreamChannels:      r.list("stream-channels"),
		VideoCodec:          r.flag("video-codec"),
		AudioCodec:          r.flag("audio-codec"),
		StreamCopy:          r.is("stream-copy"),
		AudioRate:           r.integer("audio-rate"),
		Common:              r.common,
	}
	return writing(r, (*client.Client).Mux, req)
}

func filterMedia(r *request) execution {
	out := r.setOutputOnly()
	inputs := r.list("input")
	for _, in := range inputs {
		r.needFile(in, "input")
	}
	graph := r.flag("graph")
	if graph == "" {
		r.invalid("graph", "required")
	}
	loopbackCodec := r.flag("loopback-codec")
	if loopbackCodec != "" && len(inputs) == 0 {
		r.invalid("input", "required")
	}
	req := client.FilterReq{
		Inputs:         inputs,
		Output:         out,
		Graph:          graph,
		Maps:           r.list("map"),
		Duration:       r.flag("duration"),
		LoopbackCodec:  loopbackCodec,
		LoopbackStream: r.flag("loopback-stream"),
		LoopbackTarget: r.flag("loopback-target"),
		VideoCodec:     r.flag("video-codec"),
		AudioCodec:     r.flag("audio-codec"),
		PixelFormat:    r.flag("pixel-format"),
		Format:         r.flag("format"),
		Common:         r.common,
	}
	return writing(r, (*client.Client).FilterComplex, req)
}
