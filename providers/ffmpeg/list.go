package ffmpeg

import (
	"context"

	"github.com/pascalandy/nicely/providers/ffmpeg/client"
)

func listFormats(r *request) execution {
	kind := r.flag("kind")
	if kind == "" {
		kind = "all"
	}
	return func(ctx context.Context, c *client.Client) (report, error) {
		var (
			items []client.FormatEntry
			err   error
		)
		switch kind {
		case "muxers":
			items, err = c.ListMuxers(ctx)
		case "demuxers":
			items, err = c.ListDemuxers(ctx)
		case "devices":
			items, err = c.ListDevices(ctx)
		default:
			items, err = c.ListFormats(ctx)
		}
		if err != nil {
			return report{}, err
		}
		return report{
			data:  fields{"kind": kind, "count": len(items), "formats": items},
			lines: r.count("ffmpeg.text.count", len(items)),
		}, nil
	}
}

func listCodecs(r *request) execution {
	kind := r.flag("kind")
	if kind == "" {
		kind = "all"
	}
	return func(ctx context.Context, c *client.Client) (report, error) {
		var (
			items []client.CodecEntry
			err   error
		)
		switch kind {
		case "encoders":
			items, err = c.ListEncoders(ctx)
		case "decoders":
			items, err = c.ListDecoders(ctx)
		default:
			items, err = c.ListCodecs(ctx)
		}
		if err != nil {
			return report{}, err
		}
		return report{
			data:  fields{"kind": kind, "count": len(items), "codecs": items},
			lines: r.count("ffmpeg.text.count", len(items)),
		}, nil
	}
}

func listFilters(r *request) execution {
	return func(ctx context.Context, c *client.Client) (report, error) {
		items, err := c.ListFilters(ctx)
		if err != nil {
			return report{}, err
		}
		return report{
			data:  fields{"count": len(items), "filters": items},
			lines: r.count("ffmpeg.text.count", len(items)),
		}, nil
	}
}

func listPixelFormats(r *request) execution {
	return func(ctx context.Context, c *client.Client) (report, error) {
		items, err := c.ListPixelFormats(ctx)
		if err != nil {
			return report{}, err
		}
		return report{
			data:  fields{"count": len(items), "pixel_formats": items},
			lines: r.count("ffmpeg.text.count", len(items)),
		}, nil
	}
}

func listSampleFormats(r *request) execution {
	return func(ctx context.Context, c *client.Client) (report, error) {
		items, err := c.ListSampleFormats(ctx)
		if err != nil {
			return report{}, err
		}
		return report{
			data:  fields{"count": len(items), "sample_formats": items},
			lines: r.count("ffmpeg.text.count", len(items)),
		}, nil
	}
}

func listChannelLayouts(r *request) execution {
	return func(ctx context.Context, c *client.Client) (report, error) {
		res, err := c.ListChannelLayouts(ctx)
		if err != nil {
			return report{}, err
		}
		return report{
			data:  fields{"channels": res.Channels, "layouts": res.Layouts},
			lines: r.count("ffmpeg.text.count", len(res.Layouts)),
		}, nil
	}
}

func listBitstreamFilters(r *request) execution {
	return func(ctx context.Context, c *client.Client) (report, error) {
		items, err := c.ListBitstreamFilters(ctx)
		if err != nil {
			return report{}, err
		}
		return report{
			data:  fields{"count": len(items), "bitstream_filters": items},
			lines: r.count("ffmpeg.text.count", len(items)),
		}, nil
	}
}

func listProtocols(r *request) execution {
	return func(ctx context.Context, c *client.Client) (report, error) {
		res, err := c.ListProtocols(ctx)
		if err != nil {
			return report{}, err
		}
		return report{
			data:  fields{"input": res.Input, "output": res.Output},
			lines: r.count("ffmpeg.text.count", len(res.Input)+len(res.Output)),
		}, nil
	}
}

func listDispositions(r *request) execution {
	return func(ctx context.Context, c *client.Client) (report, error) {
		items, err := c.ListDispositions(ctx)
		if err != nil {
			return report{}, err
		}
		return report{
			data:  fields{"count": len(items), "dispositions": items},
			lines: r.count("ffmpeg.text.count", len(items)),
		}, nil
	}
}

func listColors(r *request) execution {
	return func(ctx context.Context, c *client.Client) (report, error) {
		items, err := c.ListColors(ctx)
		if err != nil {
			return report{}, err
		}
		return report{
			data:  fields{"count": len(items), "colors": items},
			lines: r.count("ffmpeg.text.count", len(items)),
		}, nil
	}
}

func listHWAccels(r *request) execution {
	return func(ctx context.Context, c *client.Client) (report, error) {
		items, err := c.ListHWAccels(ctx)
		if err != nil {
			return report{}, err
		}
		return report{
			data:  fields{"count": len(items), "hwaccels": items},
			lines: r.count("ffmpeg.text.count", len(items)),
		}, nil
	}
}

func listSources(r *request) execution {
	device := r.arg(0)
	if device == "" {
		r.invalid("device", "required")
	}
	return func(ctx context.Context, c *client.Client) (report, error) {
		items, err := c.ListSources(ctx, device)
		if err != nil {
			return report{}, err
		}
		return report{
			data:  fields{"device": device, "count": len(items), "endpoints": items},
			lines: r.count("ffmpeg.text.count", len(items)),
		}, nil
	}
}

func listSinks(r *request) execution {
	device := r.arg(0)
	if device == "" {
		r.invalid("device", "required")
	}
	return func(ctx context.Context, c *client.Client) (report, error) {
		items, err := c.ListSinks(ctx, device)
		if err != nil {
			return report{}, err
		}
		return report{
			data:  fields{"device": device, "count": len(items), "endpoints": items},
			lines: r.count("ffmpeg.text.count", len(items)),
		}, nil
	}
}
