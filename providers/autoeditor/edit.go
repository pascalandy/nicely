package autoeditor

import (
	"context"

	"github.com/pascalandy/nicely/providers/autoeditor/client"
)

func (r *request) editOptions() client.EditOpts {
	opts := client.EditOpts{
		Edit:        r.flag("edit"),
		EditLevel:   r.list("edit-level"),
		WhenNormal:  r.flag("when-normal"),
		WhenSilent:  r.flag("when-silent"),
		WhenLevel:   r.list("when-level"),
		Margin:      r.flag("margin"),
		IntroMargin: r.flag("intro-margin"),
		OutroMargin: r.flag("outro-margin"),
		Smooth:      r.flag("smooth"),
		Transition:  r.flag("transition"),
		CutOut:      r.list("cut-out"),
		AddIn:       r.list("add-in"),
		SetSpeed:    r.list("set-speed"),
		SetAction:   r.list("set-action"),
		Marker:      r.list("marker"),
		FrameRate:   r.flag("frame-rate"),
		SampleRate:  r.flag("sample-rate"),
		Resolution:  r.flag("resolution"),
		Background:  r.flag("background"),
		Progress:    r.flag("progress"),
		Debug:       r.is("debug"),
		Quiet:       r.is("quiet"),
		NoCache:     r.is("no-cache"),
	}
	_, err := client.BuildEditArgs(opts)
	r.reject(err)
	return opts
}

func (r *request) renderOptions() client.RenderOpts {
	opts := client.RenderOpts{
		NoVideo:           r.is("no-video"),
		NoAudio:           r.is("no-audio"),
		NoSubtitles:       r.is("no-subtitles"),
		NoData:            r.is("no-data"),
		Faststart:         r.is("faststart"),
		NoFaststart:       r.is("no-faststart"),
		Fragmented:        r.is("fragmented"),
		NoFragmented:      r.is("no-fragmented"),
		Chapters:          r.is("chapters"),
		NoChapters:        r.is("no-chapters"),
		VideoCodec:        r.flag("video-codec"),
		VideoBitrate:      r.flag("video-bitrate"),
		CRF:               r.integer("crf"),
		GOP:               r.integer("gop"),
		VideoProfile:      r.flag("video-profile"),
		Preset:            r.flag("preset"),
		PixFmt:            r.flag("pix-fmt"),
		Scale:             r.float("scale"),
		Font:              r.flag("font"),
		NoSeek:            r.is("no-seek"),
		NoPartialLossless: r.is("no-partial-lossless"),
		AudioCodec:        r.flag("audio-codec"),
		AudioLayout:       r.flag("audio-layout"),
		AudioBitrate:      r.flag("audio-bitrate"),
		MixAudioStreams:   r.is("mix-audio-streams"),
		AudioNormalize:    r.flag("audio-normalize"),
	}
	if opts.Font != "" {
		r.needFile(opts.Font, "font")
		r.distinctFiles = append(r.distinctFiles, opts.Font)
	}
	_, err := client.BuildRenderArgs(opts)
	r.reject(err)
	return opts
}

func editMedia(r *request) execution {
	inputs := r.needInputs()
	editOpts := r.editOptions()
	renderOpts := r.renderOptions()
	timeout := r.duration("timeout", defaultCommandTimeout)
	output := r.flag("output")
	if output == "" && len(inputs) > 0 {
		output = client.DefaultOutputPath(inputs[0])
	}
	r.output = output
	r.outKind = outputSingle
	r.needMediaExt = true
	r.checkSidecars = true
	r.dryRunExtra = fields{"inputs": inputs}
	return func(ctx context.Context, c *client.Client) (report, error) {
		res, err := c.Edit(ctx, inputs, output, editOpts, renderOpts, timeout)
		if err != nil {
			return report{}, err
		}
		lines := r.text("autoeditor.text.wrote", fields{"Path": display(res.Output)})
		return report{data: res, lines: lines, warnings: res.Warnings}, nil
	}
}

func exportTimeline(r *request) execution {
	inputs := r.needInputs()
	editOpts := r.editOptions()
	timeout := r.duration("timeout", defaultCommandTimeout)
	exportOpts := client.ExportOpts{
		Format: r.flag("format"),
		Attrs:  r.list("export-attr"),
	}
	formatExt := ""
	if exportOpts.Format == "" {
		r.invalid("format", "required")
	} else {
		_, ext, err := client.BuildExportSpec(exportOpts)
		r.reject(err)
		formatExt = ext
	}
	output := r.flag("output")
	if output == "" && len(inputs) > 0 && formatExt != "" {
		output = client.DefaultExportPath(inputs[0], formatExt)
	}
	r.output = output
	r.outKind = outputSingle
	r.requiredExt = formatExt
	r.exportFormat = exportOpts.Format
	r.dryRunExtra = fields{"inputs": inputs, "format": exportOpts.Format}
	return func(ctx context.Context, c *client.Client) (report, error) {
		res, err := c.Export(ctx, inputs, output, exportOpts, editOpts, timeout)
		if err != nil {
			return report{}, err
		}
		lines := r.text("autoeditor.text.wrote", fields{"Path": display(res.Output)})
		return report{data: res, lines: lines, warnings: res.Warnings}, nil
	}
}

func clipSequence(r *request) execution {
	input := r.needSingleInput()
	editOpts := r.editOptions()
	renderOpts := r.renderOptions()
	timeout := r.duration("timeout", defaultCommandTimeout)
	output := r.flag("output")
	r.output = output
	r.outKind = outputClipSeq
	r.needMediaExt = true
	r.checkSidecars = true
	r.dryRunExtra = fields{"input": input}
	return func(ctx context.Context, c *client.Client) (report, error) {
		res, err := c.ClipSequence(ctx, input, output, editOpts, renderOpts, timeout)
		if err != nil {
			return report{}, err
		}
		lines := r.count("autoeditor.text.wrote_clips", len(res.Files))
		return report{data: res, lines: lines, warnings: res.Warnings}, nil
	}
}

func editURL(r *request) execution {
	rawURL := r.arg(0)
	if rawURL == "" {
		r.invalid("url", "required")
	} else {
		r.reject(client.ValidateURL(rawURL))
	}
	urlOpts := client.URLOpts{
		YtDlpLocation: r.flag("yt-dlp-location"),
		OutputFormat:  r.flag("output-format"),
	}
	r.reject(client.ValidateDownloadTemplate(urlOpts.OutputFormat))
	if urlOpts.YtDlpLocation != "" {
		r.needExecutable(urlOpts.YtDlpLocation, "yt-dlp-location")
		r.distinctFiles = append(r.distinctFiles, urlOpts.YtDlpLocation)
	} else {
		r.programs = append(r.programs, "yt-dlp")
	}
	timeout := r.duration("timeout", defaultCommandTimeout)
	editOpts := r.editOptions()
	renderOpts := r.renderOptions()
	output := r.flag("output")
	r.output = output
	r.outKind = outputSingle
	r.needMediaExt = true
	r.dryRunExtra = fields{"url": rawURL}
	r.dryRunPending = []pendingCheck{{
		ID:      "autoeditor.download",
		Message: r.call.Printer.T("autoeditor.pending.download"),
	}}
	return func(ctx context.Context, c *client.Client) (report, error) {
		res, err := c.EditURL(ctx, rawURL, output, urlOpts, editOpts, renderOpts, timeout)
		if err != nil {
			return report{}, err
		}
		lines := r.text("autoeditor.text.wrote", fields{"Path": display(res.Output)})
		return report{data: res, lines: lines, warnings: res.Warnings}, nil
	}
}
