package mpv

import (
	"context"

	"github.com/pascalandy/nicely/providers/mpv/client"
)

func encodeMedia(r *request) execution {
	req := client.EncodeReq{
		Input:          r.input,
		Output:         r.output,
		Force:          r.is("force"),
		Format:         r.flag("format"),
		FormatOpts:     r.list("format-opt"),
		VideoCodec:     r.flag("video-codec"),
		VideoOpts:      r.list("video-opt"),
		AudioCodec:     r.flag("audio-codec"),
		AudioOpts:      r.list("audio-opt"),
		RawTimestamps:  r.is("raw-timestamps"),
		CopyMetadata:   r.flag("copy-metadata"),
		SetMetadata:    r.list("set-metadata"),
		RemoveMetadata: r.list("remove-metadata"),
		NoAudio:        r.is("no-audio"),
		NoVideo:        r.is("no-video"),
		Tracks:         r.trackOpts(),
		Range:          r.rangeOpts(),
		Filters:        r.filterOpts(),
		Common:         r.commonOpts(),
	}
	_, err := client.ValidateEncodeReq(req)
	r.reject(err)
	if len(req.RemoveMetadata) > 0 || req.CopyMetadata == "no" {
		r.change = "mpv.confirm.metadata"
	}
	return func(ctx context.Context, c *client.Client) (report, error) {
		req.Force = r.forceAuthorized()
		res, err := c.Encode(ctx, req)
		if err != nil {
			return report{}, err
		}
		return report{
			data: res,
			lines: r.text("mpv.text.encoded", fields{
				"Output": display(res.Output),
				"Bytes":  res.Bytes,
			}),
		}, nil
	}
}

func extractFrames(r *request) execution {
	r.isDirOutput = true
	req := client.FrameExtractReq{
		Input:           r.input,
		OutputDir:       r.output,
		Force:           r.is("force"),
		Format:          r.flag("format"),
		JPEGQuality:     r.integer("jpeg-quality"),
		JPEGSourceChrom: r.flag("jpeg-source-chroma"),
		PNGCompression:  r.integer("png-compression"),
		PNGFilter:       r.integer("png-filter"),
		WebpLossless:    r.is("webp-lossless"),
		WebpQuality:     r.integer("webp-quality"),
		WebpCompression: r.integer("webp-compression"),
		JXLDistance:     r.number("jxl-distance"),
		JXLEffort:       r.integer("jxl-effort"),
		AVIFEncoder:     r.flag("avif-encoder"),
		AVIFPixfmt:      r.flag("avif-pixfmt"),
		HighBitDepth:    r.flag("high-bit-depth"),
		TagColorspace:   r.flag("tag-colorspace"),
		Tracks:          r.trackOpts(),
		Range:           r.rangeOpts(),
		Filters:         r.filterOpts(),
		Common:          r.commonOpts(),
	}
	format, _, err := client.ValidateFrameExtractReq(req)
	r.reject(err)
	r.frameFormat = format
	return func(ctx context.Context, c *client.Client) (report, error) {
		req.Force = r.forceAuthorized()
		res, err := c.ExtractFrames(ctx, req)
		if err != nil {
			return report{}, err
		}
		return report{
			data: res,
			lines: r.plural("mpv.text.frames", res.FrameCount, fields{
				"Format": res.Format,
				"Dir":    display(res.OutputDir),
			}),
		}, nil
	}
}

func extractAudio(r *request) execution {
	req := client.AudioExtractReq{
		Input:   r.input,
		Output:  r.output,
		Force:   r.is("force"),
		Raw:     r.is("raw"),
		Append:  r.is("append"),
		Tracks:  r.trackOpts(),
		Range:   r.rangeOpts(),
		Filters: r.filterOpts(),
		Common:  r.commonOpts(),
	}
	_, err := client.ValidateAudioExtractReq(req)
	r.reject(err)
	return func(ctx context.Context, c *client.Client) (report, error) {
		req.Force = r.forceAuthorized()
		res, err := c.ExtractAudio(ctx, req)
		if err != nil {
			return report{}, err
		}
		return report{
			data: res,
			lines: r.text("mpv.text.audio", fields{
				"Output":   display(res.Output),
				"Format":   res.Format,
				"Rate":     res.SampleRate,
				"Channels": res.Channels,
				"Bytes":    res.Bytes,
			}),
		}, nil
	}
}

func dumpStream(r *request) execution {
	req := client.StreamDumpReq{
		Input:  r.input,
		Output: r.output,
		Force:  r.is("force"),
		Common: r.commonOpts(),
	}
	_, err := client.ValidateStreamDumpReq(req)
	r.reject(err)
	return func(ctx context.Context, c *client.Client) (report, error) {
		req.Force = r.forceAuthorized()
		res, err := c.StreamDump(ctx, req)
		if err != nil {
			return report{}, err
		}
		return report{
			data: res,
			lines: r.text("mpv.text.dumped", fields{
				"Output": display(res.Output),
				"Bytes":  res.Bytes,
			}),
		}, nil
	}
}

func recordStream(r *request) execution {
	req := client.StreamRecordReq{
		Input:  r.input,
		Output: r.output,
		Force:  r.is("force"),
		Range:  r.rangeOpts(),
		Common: r.commonOpts(),
	}
	_, err := client.ValidateStreamRecordReq(req)
	r.reject(err)
	return func(ctx context.Context, c *client.Client) (report, error) {
		req.Force = r.forceAuthorized()
		res, err := c.StreamRecord(ctx, req)
		if err != nil {
			return report{}, err
		}
		return report{
			data: res,
			lines: r.text("mpv.text.dumped", fields{
				"Output": display(res.Output),
				"Bytes":  res.Bytes,
			}),
		}, nil
	}
}

func dumpStats(r *request) execution {
	req := client.StatsReq{
		Input:   r.input,
		Output:  r.output,
		Force:   r.is("force"),
		NoAudio: r.is("no-audio"),
		NoVideo: r.is("no-video"),
		Range:   r.rangeOpts(),
		Common:  r.commonOpts(),
	}
	_, err := client.ValidateStatsReq(req)
	r.reject(err)
	return func(ctx context.Context, c *client.Client) (report, error) {
		req.Force = r.forceAuthorized()
		res, err := c.DumpStats(ctx, req)
		if err != nil {
			return report{}, err
		}
		return report{
			data: res,
			lines: r.text("mpv.text.stats", fields{
				"Events": res.Events,
				"Output": display(res.Output),
			}),
		}, nil
	}
}
