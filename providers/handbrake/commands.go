package handbrake

import (
	"context"

	"github.com/pascalandy/nicely/providers/handbrake/client"
)

func scanMedia(r *request) execution {
	r.input = r.arg(0)
	req := client.ScanReq{
		Input:               r.input,
		Title:               r.integer("title"),
		MainFeature:         r.is("main-feature"),
		MinDuration:         r.integer("min-duration"),
		MaxDuration:         r.integer("max-duration"),
		KeepDuplicateTitles: r.is("keep-duplicate-titles"),
		Previews:            r.flag("previews"),
		NoDVDNav:            r.is("no-dvdnav"),
		Verbose:             r.integer("handbrake-verbose"),
	}
	r.reject(client.ValidateScanReq(req))
	return func(ctx context.Context, c *client.Client) (report, error) {
		res, err := c.Scan(ctx, req)
		if err != nil {
			return report{}, err
		}
		var lines []string
		if !r.call.JSON {
			for _, t := range res.Titles {
				lines = append(lines, r.call.Printer.T("handbrake.text.scan_title", fields{
					"Index": t.Index, "Name": t.Name, "Width": t.Width,
					"Height": t.Height, "Duration": t.DurationSeconds, "Codec": t.VideoCodec,
				}))
			}
		}
		return report{
			data: fields{
				"handbrake_version": res.HandBrakeVersion,
				"main_feature":      res.MainFeature,
				"titles":            res.Titles,
			},
			lines: lines,
		}, nil
	}
}

func listPresets(r *request) execution {
	req := client.PresetListReq{
		ImportFiles: r.list("preset-import-file"),
		ImportGUI:   r.is("preset-import-gui"),
		Verbose:     r.integer("handbrake-verbose"),
	}
	for _, file := range req.ImportFiles {
		r.reject(client.ValidateRegularFile(file, "preset-import-file"))
	}
	r.reject(client.ValidateVerbose(req.Verbose))
	return func(ctx context.Context, c *client.Client) (report, error) {
		res, err := c.ListPresets(ctx, req)
		if err != nil {
			return report{}, err
		}
		var lines []string
		if !r.call.JSON {
			for _, p := range res.Presets {
				cat := p.Category
				if cat != "" {
					cat += "/"
				}
				lines = append(lines, r.call.Printer.T("handbrake.text.preset", fields{"Category": cat, "Name": p.Name}))
			}
		}
		return report{data: fields{"presets": res.Presets}, lines: lines}, nil
	}
}

func exportPreset(r *request) execution {
	name := r.arg(0)
	r.reject(client.ValidatePresetName(name))
	req := client.PresetExportReq{
		Name:        name,
		Description: r.flag("description"),
		Opts:        r.encodeOpts(),
	}
	return func(ctx context.Context, c *client.Client) (report, error) {
		res, err := c.ExportPreset(ctx, req)
		if err != nil {
			return report{}, err
		}
		var lines []string
		if !r.call.JSON {
			lines = []string{r.call.Printer.T("handbrake.text.exported", fields{"Name": display(name)})}
		}
		return report{data: fields{"preset": res.Preset}, lines: lines}, nil
	}
}

func writePreset(r *request) execution {
	name, out := r.arg(0), r.arg(1)
	r.reject(client.ValidatePresetName(name))
	r.outputs = []string{out}
	r.singleOut = true
	req := client.PresetWriteReq{
		Name:        name,
		Description: r.flag("description"),
		Output:      out,
		Opts:        r.encodeOpts(),
	}
	for _, input := range req.Opts.PresetImportFiles {
		r.reject(client.ValidateDistinctPaths(input, out, "output"))
	}
	return func(ctx context.Context, c *client.Client) (report, error) {
		req.AllowOverwrite = r.allowOverwrite
		res, err := c.WritePreset(ctx, req)
		if err != nil {
			return report{}, err
		}
		var lines []string
		if !r.call.JSON {
			lines = []string{r.call.Printer.T("handbrake.text.wrote", fields{"Path": display(res.Output), "Bytes": res.Bytes})}
		}
		return report{data: fields{"output": res.Output, "bytes": res.Bytes}, lines: lines}, nil
	}
}

type encoderListMethod func(*client.Client, context.Context, string, *int) (client.EncoderListResult, error)

func encoderCapability(method encoderListMethod) prepare {
	return func(r *request) execution {
		encoder := r.arg(0)
		r.reject(client.ValidateChoice("encoder", encoder, client.ValidVideoEncoders))
		verbose := r.integer("handbrake-verbose")
		r.reject(client.ValidateVerbose(verbose))
		return func(ctx context.Context, c *client.Client) (report, error) {
			res, err := method(c, ctx, encoder, verbose)
			if err != nil {
				return report{}, err
			}
			var lines []string
			if !r.call.JSON {
				lines = append(lines, res.Values...)
			}
			return report{data: fields{"encoder": res.Encoder, "values": res.Values}, lines: lines}, nil
		}
	}
}

func encodeMedia(r *request) execution {
	r.input = r.arg(0)
	out := r.arg(1)
	r.reject(client.ValidateInputSource(r.input, "input"))
	r.outputs = []string{out}
	r.singleOut = true
	req := client.EncodeReq{
		Input:  r.input,
		Output: out,
		Opts:   r.encodeOpts(),
	}
	return func(ctx context.Context, c *client.Client) (report, error) {
		req.AllowOverwrite = r.allowOverwrite
		res, err := c.Encode(ctx, req)
		if err != nil {
			return report{}, err
		}
		var lines []string
		if !r.call.JSON {
			lines = []string{r.call.Printer.T("handbrake.text.wrote", fields{"Path": display(res.Output), "Bytes": res.Bytes})}
		}
		return report{data: fields{"output": res.Output, "bytes": res.Bytes}, lines: lines}, nil
	}
}

func runQueue(r *request) execution {
	r.queueFile = r.arg(0)
	r.input = r.queueFile
	jobs, err := client.InspectQueue(r.queueFile)
	if err != nil {
		r.reject(err)
		return nil
	}
	r.reject(client.ValidateQueueJobs(jobs))
	for _, job := range jobs {
		r.outputs = append(r.outputs, job.Output)
	}
	req := client.QueueRunReq{
		QueueFile: r.queueFile,
		Verbose:   r.integer("handbrake-verbose"),
	}
	r.reject(client.ValidateVerbose(req.Verbose))
	return func(ctx context.Context, c *client.Client) (report, error) {
		req.AllowOverwrite = r.allowOverwrite
		res, err := c.RunQueue(ctx, req)
		if err != nil {
			return report{}, err
		}
		var lines []string
		if !r.call.JSON {
			lines = []string{r.call.Printer.N("handbrake.text.queue_done", len(res.Outputs), fields{"Queue": display(res.QueueFile)})}
		}
		return report{data: fields{"queue_file": res.QueueFile, "outputs": res.Outputs}, lines: lines}, nil
	}
}
