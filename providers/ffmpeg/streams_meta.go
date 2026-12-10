package ffmpeg

import "github.com/pascalandy/nicely/providers/ffmpeg/client"

func subtitleAdd(r *request) execution {
	in, out := r.setIO()
	sub := r.flag("subtitle")
	r.needFile(sub, "subtitle")
	req := client.SubtitleAddReq{
		Input:          in,
		Subtitle:       sub,
		Output:         out,
		SubtitleCodec:  r.flag("subtitle-codec"),
		FixSubDuration: r.is("fix-sub-duration"),
		FixSubHeartbt:  r.is("fix-sub-duration-heartbeat"),
		CanvasSize:     r.flag("canvas-size"),
		Language:       r.flag("language"),
		Common:         r.common,
	}
	return writing(r, (*client.Client).SubtitleAdd, req)
}

func subtitleExtract(r *request) execution {
	in, out := r.setIO()
	req := client.SubtitleExtractReq{
		Input:         in,
		Output:        out,
		Stream:        r.flag("stream"),
		SubtitleCodec: r.flag("subtitle-codec"),
		SubtitleBSF:   r.flag("subtitle-bsf"),
		Format:        r.flag("format"),
		Common:        r.common,
	}
	return writing(r, (*client.Client).SubtitleExtract, req)
}

func subtitleStrip(r *request) execution {
	in, out := r.setIO()
	r.change = "ffmpeg.confirm.strip_subtitles"
	return writing(r, (*client.Client).SubtitleStrip, client.SubtitleStripReq{
		Input: in, Output: out, Common: r.common,
	})
}

func metadataSet(r *request) execution {
	in, out := r.setIO()
	req := client.MetadataSetReq{
		Input:              in,
		Output:             out,
		Tags:               r.list("tag"),
		StreamTags:         r.list("stream-tag"),
		KeepMetadata:       r.list("keep-metadata"),
		KeepStreamMetadata: r.list("keep-stream-metadata"),
		MapMetadata:        r.flag("map-metadata"),
		MapChapters:        r.flag("map-chapters"),
		Dispositions:       r.list("disposition"),
		Timestamp:          r.flag("timestamp"),
		DisplayRotation:    r.floatFlag("display-rotation"),
		DisplayHFlip:       r.is("display-hflip"),
		DisplayVFlip:       r.is("display-vflip"),
		Stereo3D:           r.flag("stereo3d"),
		MasteringDisplay:   r.flag("mastering-display"),
		ContentLight:       r.flag("content-light"),
		Timecode:           r.flag("timecode"),
		FrameRate:          r.flag("rate"),
		Size:               r.flag("size"),
		StreamCopy:         r.is("stream-copy"),
		Common:             r.common,
	}
	return writing(r, (*client.Client).MetadataSet, req)
}

func attachmentAdd(r *request) execution {
	in, out := r.setIO()
	file := r.flag("file")
	r.needFile(file, "file")
	req := client.AttachmentAddReq{
		Input:    in,
		File:     file,
		Output:   out,
		MimeType: r.flag("mime-type"),
		Common:   r.common,
	}
	return writing(r, (*client.Client).AttachmentAdd, req)
}

func attachmentExtract(r *request) execution {
	in, out := r.setIO()
	req := client.AttachmentExtractReq{
		Input:  in,
		Output: out,
		Stream: r.flag("stream"),
		Common: r.common,
	}
	return writing(r, (*client.Client).AttachmentExtract, req)
}

func attachmentExtractAll(r *request) execution {
	in, out := r.setIO()
	r.outputDir = true
	req := client.AttachmentExtractAllReq{
		Input:     in,
		OutputDir: out,
		Common:    r.common,
	}
	return writing(r, (*client.Client).AttachmentExtractAll, req)
}

func captureMedia(r *request) execution {
	out := r.setOutputOnly()
	inFmt := r.flag("input-format")
	if inFmt == "" {
		r.invalid("input-format", "required")
	}
	source := r.flag("source")
	if source == "" {
		r.invalid("source", "required")
	}
	dur := r.flag("duration")
	if dur == "" {
		r.invalid("duration", "required")
	}
	ch := r.integer("channels")
	if ch != nil && *ch <= 0 {
		r.invalid("channels", "positive")
	}
	req := client.CaptureReq{
		Output:      out,
		InputFormat: inFmt,
		Source:      source,
		Duration:    dur,
		Channels:    ch,
		VideoSize:   r.flag("video-size"),
		FrameRate:   r.flag("framerate"),
		VideoCodec:  r.flag("video-codec"),
		AudioCodec:  r.flag("audio-codec"),
		PixelFormat: r.flag("pixel-format"),
		Common:      r.common,
	}
	return writing(r, (*client.Client).Capture, req)
}

func generateMedia(r *request) execution {
	out := r.setOutputOnly()
	vsrc := r.flag("video-source")
	asrc := r.flag("audio-source")
	if vsrc == "" && asrc == "" {
		r.invalid("video-source", "generate_source")
	}
	req := client.GenerateReq{
		Output:      out,
		VideoSource: vsrc,
		AudioSource: asrc,
		Duration:    r.flag("duration"),
		VideoCodec:  r.flag("video-codec"),
		AudioCodec:  r.flag("audio-codec"),
		PixelFormat: r.flag("pixel-format"),
		Tags:        r.list("tag"),
		Common:      r.common,
	}
	return writing(r, (*client.Client).Generate, req)
}

func exportSDP(r *request) execution {
	in, out := r.setIO()
	req := client.ExportSDPReq{
		Input:      in,
		Output:     out,
		Duration:   r.flag("duration"),
		VideoCodec: r.flag("video-codec"),
		Common:     r.common,
	}
	return writing(r, (*client.Client).ExportSDP, req)
}
