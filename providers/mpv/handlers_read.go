package mpv

import (
	"context"
	"errors"

	"github.com/pascalandy/nicely/providers/mpv/client"
	"github.com/pascalandy/nicely/sdk/contract"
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
	r.optionalOutput = true
	r.isSocketOutput = true
	req := client.PlayReq{
		Inputs:              r.call.Args,
		Stdin:               r.is("stdin"),
		StdinReader:         r.call.Stdin,
		Playlist:            r.flag("playlist"),
		PlaylistStart:       r.integer("playlist-start"),
		LoadUnsafePlaylists: r.is("load-unsafe-playlists"),
		ScopePlaylist:       r.is("scope-playlist"),
		KeepOpen:            r.flag("keep-open"),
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
		Force:               r.is("force"),
		Tracks:              r.trackOpts(),
		Range:               r.rangeOpts(),
		Filters:             r.filterOpts(),
		RawVideo:            r.rawVideoOpts(),
		Common:              r.commonOpts(),
	}
	r.output = req.IPCServer
	switch {
	case req.Stdin:
		r.input = "-"
	case len(req.Inputs) > 0:
		r.input = req.Inputs[0]
	default:
		r.input = req.Playlist
	}
	_, _, _, err := client.ValidatePlayReq(req)
	r.reject(err)
	return func(ctx context.Context, c *client.Client) (report, error) {
		req.Force = r.forceAuthorized()
		res, err := c.Play(ctx, req)
		var partial *client.PartialPlaybackError
		if err != nil && !errors.As(err, &partial) {
			return report{}, err
		}
		items := buildBatchItems(r, res.Items)
		if err != nil {
			return report{
				data:    res,
				results: items,
				errs:    []contract.Problem{r.makeProblem(client.CodePartialPlayback, "mpv.error.partial", "mpv.hint.partial", nil)},
			}, nil
		}
		return report{
			data:    res,
			results: items,
			lines:   r.text("mpv.text.played", nil),
		}, nil
	}
}

func buildBatchItems(r *request, items []client.PlayItemResult) []contract.Item {
	out := make([]contract.Item, 0, len(items))
	for _, it := range items {
		ci := contract.Item{Data: it}
		if !it.OK {
			code := contract.Code(it.ErrorCode)
			if code == "" {
				code = client.CodeInvalidMedia
			}
			if code == client.CodeFileNotFound {
				ci.Errors = []contract.Problem{r.makeProblem(code, "mpv.error.file", "mpv.hint.file", fields{"Path": display(it.Input)})}
			} else {
				ci.Errors = []contract.Problem{r.makeProblem(client.CodeInvalidMedia, "mpv.error.media", "mpv.hint.media", nil)}
			}
		}
		out = append(out, ci)
	}
	return out
}

func listCapabilities(r *request) execution {
	kind := r.arg(0)
	if kind == "" {
		r.invalid("kind", "required")
		return nil
	}
	filter := r.flag("filter")
	return func(ctx context.Context, c *client.Client) (report, error) {
		var (
			res client.ListResult
			err error
		)
		if filter == "" {
			res, err = c.List(ctx, kind)
		} else {
			res, err = c.ListWithFilter(ctx, kind, filter)
		}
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
