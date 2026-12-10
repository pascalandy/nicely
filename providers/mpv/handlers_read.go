package mpv

import (
	"context"

	"github.com/pascalandy/nicely/providers/mpv/client"
)

func inspectMedia(r *request) execution {
	socket := r.flag("socket")
	input := r.arg(0)
	if (socket == "" && input == "") || (socket != "" && input != "") {
		r.invalid("input", "inspect_target")
		return nil
	}
	props := r.list("property")
	if socket != "" {
		req := client.InspectSocketReq{Socket: socket, Properties: props}
		return func(ctx context.Context, c *client.Client) (report, error) {
			res, err := c.InspectSocket(ctx, req)
			if err != nil {
				return report{}, err
			}
			return inspectReport(r, res), nil
		}
	}
	r.input = input
	req := client.InspectReq{
		Input:      input,
		Tracks:     r.trackOpts(),
		RawVideo:   r.rawVideoOpts(),
		Common:     r.commonOpts(),
		Properties: props,
	}
	return func(ctx context.Context, c *client.Client) (report, error) {
		res, err := c.Inspect(ctx, req)
		if err != nil {
			return report{}, err
		}
		return inspectReport(r, res), nil
	}
}

func inspectReport(r *request, res client.InspectResult) report {
	return report{
		data: res,
		lines: r.text("mpv.text.inspect", fields{
			"Filename": res.Filename,
			"Format":   res.FileFormat,
			"Tracks":   len(res.Tracks),
		}),
	}
}

func playMedia(r *request) execution {
	req := client.PlayReq{
		Inputs:              r.call.Args,
		Playlist:            r.flag("playlist"),
		PlaylistStart:       r.integer("playlist-start"),
		LoadUnsafePlaylists: r.is("load-unsafe-playlists"),
		Headless:            r.is("headless"),
		VideoOutput:         r.flag("video-output"),
		AudioOutput:         r.flag("audio-output"),
		Fullscreen:          r.is("fullscreen"),
		NoAudio:             r.is("no-audio"),
		NoVideo:             r.is("no-video"),
		Title:               r.flag("title"),
		Profile:             r.flag("profile"),
		Untimed:             r.is("untimed"),
		Hwdec:               r.flag("hwdec"),
		HwdecCodecs:         r.flag("hwdec-codecs"),
		IPCServer:           r.flag("ipc-server"),
		Tracks:              r.trackOpts(),
		Range:               r.rangeOpts(),
		Filters:             r.filterOpts(),
		RawVideo:            r.rawVideoOpts(),
		Common:              r.commonOpts(),
	}
	if len(req.Inputs) > 0 {
		r.input = req.Inputs[0]
	} else {
		r.input = req.Playlist
	}
	return func(ctx context.Context, c *client.Client) (report, error) {
		res, err := c.Play(ctx, req)
		if err != nil {
			return report{}, err
		}
		return report{data: res, lines: r.text("mpv.text.played", nil)}, nil
	}
}

func listCapabilities(r *request) execution {
	kind := r.arg(0)
	if kind == "" {
		r.invalid("kind", "required")
		return nil
	}
	return func(ctx context.Context, c *client.Client) (report, error) {
		res, err := c.List(ctx, kind)
		if err != nil {
			return report{}, err
		}
		return report{
			data: res,
			lines: r.plural("mpv.text.list", res.Count, fields{
				"Kind": res.Kind,
			}),
		}, nil
	}
}
