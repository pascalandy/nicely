package ffmpeg

import (
	"context"

	"github.com/pascalandy/nicely/providers/ffmpeg/client"
)

func audioExtract(r *request) execution {
	in, out := r.setIO()
	req := client.AudioExtractReq{
		Input:        in,
		Output:       out,
		Codec:        r.flag("codec"),
		Bitrate:      r.flag("bitrate"),
		SampleRate:   r.integer("sample-rate"),
		Channels:     r.integer("channels"),
		SampleFormat: r.flag("sample-format"),
		Quality:      r.flag("quality"),
		Filter:       r.flag("filter"),
		Common:       r.common,
	}
	return writing(r, (*client.Client).AudioExtract, req)
}

func audioConvert(r *request) execution {
	in, out := r.setIO()
	id3v2 := r.integer("id3v2-version")
	if id3v2 != nil && *id3v2 != 0 && *id3v2 != 3 && *id3v2 != 4 {
		r.reject(&client.UsageError{Name: "id3v2-version", HintKey: "choice", HintData: fields{"Values": "0 3 4"}})
	}
	req := client.AudioConvertReq{
		Input:          in,
		Output:         out,
		Codec:          r.flag("codec"),
		Bitrate:        r.flag("bitrate"),
		SampleRate:     r.integer("sample-rate"),
		Channels:       r.integer("channels"),
		SampleFormat:   r.flag("sample-format"),
		ChannelLayout:  r.flag("channel-layout"),
		GuessLayoutMax: r.integer("guess-layout-max"),
		Quality:        r.flag("quality"),
		Filter:         r.flag("filter"),
		ID3v2Version:   id3v2,
		AudioPad:       r.is("audio-pad"),
		Common:         r.common,
	}
	return writing(r, (*client.Client).AudioConvert, req)
}

func audioStrip(r *request) execution {
	in, out := r.setIO()
	r.change = "ffmpeg.confirm.strip_audio"
	return writing(r, (*client.Client).AudioStrip, client.AudioStripReq{
		Input: in, Output: out, Common: r.common,
	})
}

func videoGIF(r *request) execution {
	in, out := r.setIO()
	fps := 10
	if n := r.integer("fps"); n != nil {
		if *n <= 0 {
			r.invalid("fps", "positive")
		}
		fps = *n
	}
	width := 320
	if n := r.integer("width"); n != nil {
		if *n <= 0 {
			r.invalid("width", "positive")
		}
		width = *n
	}
	req := client.VideoGIFReq{
		Input:    in,
		Output:   out,
		FPS:      fps,
		Width:    width,
		Start:    r.flag("start"),
		Duration: r.flag("duration"),
		Common:   r.common,
	}
	return writing(r, (*client.Client).VideoGIF, req)
}

func videoFrames(r *request) execution {
	in, out := r.setIO()
	r.framePat = true
	frames := r.integer("frames")
	if frames != nil && *frames <= 0 {
		r.invalid("frames", "positive")
	}
	req := client.VideoFramesReq{
		Input:    in,
		Output:   out,
		Rate:     r.flag("rate"),
		Size:     r.flag("size"),
		Frames:   frames,
		Start:    r.flag("start"),
		Duration: r.flag("duration"),
		Scale:    r.flag("scale"),
		Common:   r.common,
	}
	r.reject(req.Validate())
	return func(ctx context.Context, c *client.Client) (report, error) {
		req.Common.NoOverwrite = !r.forceAuthorized()
		result, err := c.VideoFrames(ctx, req)
		if err != nil {
			return report{}, err
		}
		return r.writeReport(result), nil
	}
}

func videoFromImages(r *request) execution {
	r.noPosInput = true
	pattern := r.arg(0)
	if pattern == "" {
		r.invalid("input", "required")
	}
	r.output = r.arg(1)
	patternType := r.flag("pattern-type")
	r.reject(client.ValidatePatternType(patternType))
	req := client.VideoFromImagesReq{
		Pattern:     pattern,
		Output:      r.output,
		FrameRate:   r.flag("rate"),
		InputRate:   r.flag("framerate"),
		PatternType: patternType,
		Size:        r.flag("size"),
		VideoCodec:  r.flag("video-codec"),
		PixelFormat: r.flag("pixel-format"),
		Common:      r.common,
	}
	return writing(r, (*client.Client).VideoFromImages, req)
}

func videoScale(r *request) execution {
	in, out := r.setIO()
	fpsMode := r.flag("fps-mode")
	r.reject(client.ValidateFPSMode(fpsMode))
	rate := r.flag("rate")
	fpsMax := r.flag("fps-max")
	if rate != "" && fpsMax != "" {
		r.invalid("fps-max", "rate_or_fps_max")
	}
	req := client.VideoScaleReq{
		Input:         in,
		Output:        out,
		Filter:        r.flag("filter"),
		Size:          r.flag("size"),
		SWSFlags:      r.flag("sws-flags"),
		Rate:          rate,
		FPSMax:        fpsMax,
		FPSMode:       fpsMode,
		ForceFPS:      r.is("force-fps"),
		Aspect:        r.flag("aspect"),
		PixelFormat:   r.flag("pixel-format"),
		VideoCodec:    r.flag("video-codec"),
		Autorotate:    r.optBool("autorotate"),
		Autoscale:     r.optBool("autoscale"),
		ApplyCropping: r.flag("apply-cropping"),
		Common:        r.common,
	}
	return writing(r, (*client.Client).VideoScale, req)
}

func videoTwoPass(r *request) execution {
	in, out := r.setIO()
	bitrate := r.flag("video-bitrate")
	if bitrate == "" {
		r.invalid("video-bitrate", "required")
	}
	passLog := r.flag("pass-log-file")
	for _, logPath := range client.PassLogFiles(passLog) {
		r.addOutput(logPath, "pass-log-file")
	}
	req := client.VideoTwoPassReq{
		Input:        in,
		Output:       out,
		VideoCodec:   r.flag("video-codec"),
		VideoBitrate: bitrate,
		AudioCodec:   r.flag("audio-codec"),
		PassLogFile:  passLog,
		Common:       r.common,
	}
	return writing(r, (*client.Client).VideoTwoPass, req)
}
