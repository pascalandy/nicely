package autoeditor

import (
	"context"
	"fmt"

	"github.com/pascalandy/nicely/providers/autoeditor/client"
)

func infoMedia(r *request) execution {
	inputs := r.needInputs()
	return func(ctx context.Context, c *client.Client) (report, error) {
		files, err := c.InfoMedia(ctx, inputs)
		if err != nil {
			return report{}, err
		}
		var lines []string
		if !r.call.JSON {
			for _, f := range files {
				lines = append(lines, r.call.Printer.T("autoeditor.text.info_media", fields{
					"Path":     display(f.Path),
					"Video":    len(f.Video),
					"Audio":    len(f.Audio),
					"Subtitle": len(f.Subtitle),
					"Duration": fmt.Sprintf("%.2f", f.Container.Duration),
				}))
			}
		}
		return report{data: fields{"files": files}, lines: lines}, nil
	}
}

func infoFormats(kind string) prepare {
	return func(r *request) execution {
		ext := r.arg(0)
		if ext == "" {
			r.invalid("ext", "required")
		}
		return func(ctx context.Context, c *client.Client) (report, error) {
			res, err := c.InfoFormats(ctx, kind, ext)
			if err != nil {
				return report{}, err
			}
			lines := r.text("autoeditor.text.formats", fields{
				"Ext":      res.Ext,
				"Kind":     res.Kind,
				"Video":    len(res.Video),
				"Audio":    len(res.Audio),
				"Subtitle": len(res.Subtitle),
			})
			return report{data: res, lines: lines}, nil
		}
	}
}

func descMedia(r *request) execution {
	inputs := r.needInputs()
	return func(ctx context.Context, c *client.Client) (report, error) {
		entries, err := c.Desc(ctx, inputs)
		if err != nil {
			return report{}, err
		}
		var lines []string
		if !r.call.JSON {
			for _, e := range entries {
				desc := e.Description
				if !e.HasDescription {
					desc = r.call.Printer.T("autoeditor.text.no_desc")
				}
				lines = append(lines, r.call.Printer.T("autoeditor.text.desc", fields{
					"Path":        display(e.Path),
					"Description": desc,
				}))
			}
		}
		return report{data: fields{"files": entries}, lines: lines}, nil
	}
}

func levelsMedia(r *request) execution {
	input := r.needSingleInput()
	opts := client.LevelsOpts{
		Edit:     r.flag("edit"),
		Timebase: r.flag("timebase"),
		Display:  r.flag("display"),
		NoCache:  r.is("no-cache"),
	}
	_, err := client.BuildLevelsArgs(opts)
	r.reject(err)
	timeout := r.duration("timeout", defaultCommandTimeout)
	return func(ctx context.Context, c *client.Client) (report, error) {
		res, err := c.Levels(ctx, input, opts, timeout)
		if err != nil {
			return report{}, err
		}
		var lines []string
		if !r.call.JSON {
			lines = []string{r.call.Printer.N("autoeditor.text.levels", len(res.Values), fields{
				"Input":   display(res.Input),
				"Method":  res.Method,
				"Display": res.Display,
			})}
		}
		return report{data: res, lines: lines}, nil
	}
}

func subdumpMedia(r *request) execution {
	inputs := r.needInputs()
	return func(ctx context.Context, c *client.Client) (report, error) {
		files, err := c.Subdump(ctx, inputs)
		if err != nil {
			return report{}, err
		}
		var lines []string
		if !r.call.JSON {
			for _, f := range files {
				lines = append(lines, r.call.Printer.T("autoeditor.text.subdump", fields{
					"Path":   display(f.Path),
					"Tracks": len(f.Tracks),
				}))
			}
		}
		return report{data: fields{"files": files}, lines: lines}, nil
	}
}

func cacheList(r *request) execution {
	return func(ctx context.Context, c *client.Client) (report, error) {
		res, err := c.CacheList(ctx)
		if err != nil {
			return report{}, err
		}
		var lines []string
		if len(res.Entries) == 0 {
			lines = r.text("autoeditor.text.cache_empty", nil)
		} else if !r.call.JSON {
			lines = []string{r.call.Printer.N("autoeditor.text.cache_total", len(res.Entries), fields{
				"Total": res.TotalText,
			})}
		}
		return report{data: res, lines: lines}, nil
	}
}

func cacheClear(r *request) execution {
	r.outKind = outputNone
	r.change = "autoeditor.confirm.cache_clear"
	return func(ctx context.Context, c *client.Client) (report, error) {
		if err := c.CacheClear(ctx); err != nil {
			return report{}, err
		}
		return report{
			data:  fields{"cleared": true},
			lines: r.text("autoeditor.text.cache_cleared", nil),
		}, nil
	}
}

func previewMedia(r *request) execution {
	inputs := r.needInputs()
	opts := r.editOptions()
	timeout := r.duration("timeout", defaultCommandTimeout)
	return func(ctx context.Context, c *client.Client) (report, error) {
		res, err := c.Preview(ctx, inputs, opts, timeout)
		if err != nil {
			return report{}, err
		}
		lines := r.text("autoeditor.text.preview", fields{
			"Input":   res.Length.Input.Duration,
			"Output":  res.Length.Output.Duration,
			"Percent": fmt.Sprintf("%.1f", res.Length.Output.Percent),
			"Clips":   res.Clips.Amount,
			"Cuts":    res.Cuts.Amount,
		})
		return report{data: res, lines: lines, warnings: res.Warnings}, nil
	}
}
