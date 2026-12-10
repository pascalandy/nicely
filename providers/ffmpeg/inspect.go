package ffmpeg

import (
	"context"

	"github.com/pascalandy/nicely/providers/ffmpeg/client"
)

func inspectMedia(r *request) execution {
	r.input = r.arg(0)
	r.needFile(r.input, "input")
	r.reject(client.ValidateInspectLogLevel(r.common.LogLevel))
	req := client.InspectReq{
		Input:           r.input,
		InputFormat:     r.flag("input-format"),
		IncludeGraph:    r.is("graph"),
		GraphFormat:     "json",
		DumpPackets:     r.is("dump-packets"),
		DumpHex:         r.is("dump-hex"),
		DebugTimestamps: r.is("debug-timestamps"),
		Duration:        r.flag("duration"),
		Common:          r.common,
	}
	r.reject(req.Validate())
	return func(ctx context.Context, c *client.Client) (report, error) {
		res, err := c.Inspect(ctx, req)
		if err != nil {
			return report{}, err
		}
		data := fields{
			"input":    res.Input,
			"format":   res.Format,
			"duration": res.Duration,
			"streams":  res.Streams,
		}
		if res.Start != "" {
			data["start"] = res.Start
		}
		if res.Bitrate != "" {
			data["bitrate"] = res.Bitrate
		}
		if len(res.Metadata) > 0 {
			data["metadata"] = res.Metadata
		}
		if len(res.Chapters) > 0 {
			data["chapters"] = res.Chapters
		}
		if res.Graph != nil {
			data["graph"] = res.Graph
		}
		if res.PacketLines > 0 {
			data["packet_lines"] = res.PacketLines
		}
		if res.DebugLines > 0 {
			data["debug_lines"] = res.DebugLines
		}
		return report{
			data:  data,
			lines: r.text("ffmpeg.text.inspected", fields{"Format": res.Format, "Streams": len(res.Streams)}),
		}, nil
	}
}

func verifyMedia(r *request) execution {
	r.input = r.arg(0)
	r.needFile(r.input, "input")
	maxErr := r.floatFlag("max-error-rate")
	if maxErr != nil && (*maxErr < 0 || *maxErr > 1) {
		r.invalid("max-error-rate", "error_rate_range")
	}
	req := client.VerifyReq{
		Input:        r.input,
		StrictError:  r.is("strict-error"),
		MaxErrorRate: maxErr,
		AbortOn:      r.flag("abort-on"),
		Common:       r.common,
	}
	r.reject(req.Validate())
	return func(ctx context.Context, c *client.Client) (report, error) {
		res, err := c.Verify(ctx, req)
		if err != nil {
			return report{}, err
		}
		data := fields{"input": res.Input, "valid": res.Valid}
		if res.Progress != nil {
			data["progress"] = res.Progress
		}
		if res.Benchmark != nil {
			data["benchmark"] = res.Benchmark
		}
		return report{
			data:  data,
			lines: r.text("ffmpeg.text.verified", fields{"Path": display(res.Input)}),
		}, nil
	}
}

func metadataRead(r *request) execution {
	r.input = r.arg(0)
	r.needFile(r.input, "input")
	req := client.MetadataReadReq{
		Input:       r.input,
		MapMetadata: r.flag("map-metadata"),
		Common:      r.common,
	}
	r.reject(req.Validate())
	return func(ctx context.Context, c *client.Client) (report, error) {
		res, err := c.ReadMetadata(ctx, req)
		if err != nil {
			return report{}, err
		}
		return report{
			data:  fields{"input": res.Input, "tags": res.Tags, "chapters": res.Chapters},
			lines: r.count("ffmpeg.text.count", len(res.Tags)),
		}, nil
	}
}
