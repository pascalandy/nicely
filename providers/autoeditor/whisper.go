package autoeditor

import (
	"context"
	"strings"

	"github.com/pascalandy/nicely/providers/autoeditor/client"
)

func (r *request) whisperOptions() client.WhisperOpts {
	opts := client.WhisperOpts{
		Format:     r.flag("format"),
		Language:   r.flag("language"),
		SplitWords: r.is("split-words"),
		Translate:  r.is("translate"),
		Queue:      r.float("queue"),
		Prompt:     r.flag("prompt"),
		Threads:    r.integer("threads"),
		Threshold:  r.float("threshold"),
		Debug:      r.is("debug"),
	}
	_, err := client.BuildWhisperArgs(opts)
	r.reject(err)
	return opts
}

func whisperTranscribe(r *request) execution {
	input := r.needSingleInput()
	model := r.arg(1)
	r.needFile(model, "model")
	opts := r.whisperOptions()
	timeout := r.duration("timeout", defaultCommandTimeout)
	return func(ctx context.Context, c *client.Client) (report, error) {
		res, err := c.WhisperTranscribe(ctx, input, model, opts, timeout)
		if err != nil {
			return report{}, err
		}
		var lines []string
		if !r.call.JSON {
			trimmed := strings.TrimRight(res.Text, "\n")
			if trimmed != "" {
				lines = []string{trimmed}
			}
		}
		return report{data: res, lines: lines, warnings: res.Warnings}, nil
	}
}

func whisperWrite(r *request) execution {
	input := r.needSingleInput()
	model := r.arg(1)
	r.needFile(model, "model")
	r.distinctFiles = append(r.distinctFiles, model)
	output := r.arg(2)
	opts := r.whisperOptions()
	timeout := r.duration("timeout", defaultCommandTimeout)
	r.output = output
	r.outKind = outputSingle
	r.dryRunExtra = fields{"input": input}
	return func(ctx context.Context, c *client.Client) (report, error) {
		res, err := c.WhisperWrite(ctx, input, model, output, opts, timeout)
		if err != nil {
			return report{}, err
		}
		lines := r.text("autoeditor.text.wrote", fields{"Path": display(res.Output)})
		return report{data: res, lines: lines, warnings: res.Warnings}, nil
	}
}
