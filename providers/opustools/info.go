package opustools

import (
	"context"
	"strings"

	"github.com/pascalandy/nicely/providers/opustools/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
)

// shownProblems bounds the problems of the answer. A damaged file can give one for each gap.
const shownProblems = 50

func info(ctx context.Context, call provider.Call) contract.Outcome {
	input := ""
	if len(call.Args) == 1 {
		input = call.Args[0]
	}
	res, err := tool.Info(ctx, call, input)
	if err != nil {
		return failure(call, err)
	}
	valid := len(res.Warnings)+len(res.Errors) == 0
	state := "opustools.text.valid"
	if !valid {
		state = "opustools.text.problems"
	}
	provider.PrintLine(call, call.Printer.T(state, fields{"Input": provider.Display(input), "Warnings": len(res.Warnings), "Errors": len(res.Errors)}))
	streams, seconds, comments, pictures := []fields{}, 0.0, 0, 0
	for _, s := range res.Streams {
		streams = append(streams, stream(s))
		seconds, comments, pictures = seconds+s.Seconds, comments+len(s.Comments), pictures+s.Pictures
		printStream(call, s)
	}
	problems := append(append([]string{}, res.Errors...), res.Warnings...)
	problems = problems[:min(len(problems), shownProblems)]
	for _, line := range problems {
		provider.PrintLine(call, i18n.Clip(line))
	}
	first := res.Streams[0]
	return contract.Outcome{Data: fields{
		"valid": valid, "warning_count": len(res.Warnings), "error_count": len(res.Errors),
		"problems": problems, "stream_count": len(res.Streams), "seconds": round(seconds, 3), "channels": first.Channels, "comments": comments, "pictures": pictures,
		"streams": streams,
	}}
}

func stream(s client.Stream) fields {
	tags := []fields{}
	for _, c := range s.Comments {
		name, value, _ := strings.Cut(c, "=")
		tags = append(tags, fields{"name": name, "value": value})
	}
	return fields{
		"number": s.Number, "serial": s.Serial, "encoder": s.Encoder, "tags": tags, "empty": s.Empty, "pre_skip": s.PreSkip,
		"gain_db": s.Gain, "channels": s.Channels, "input_sample_rate": s.Rate, "packet_ms": s.PacketMS, "bytes": s.Bytes,
		"overhead_percent": s.Overhead, "seconds": s.Seconds, "kbps": s.Bitrate, "constant_bitrate": s.Constant,
	}
}

func printStream(call provider.Call, s client.Stream) {
	if s.Empty {
		provider.PrintLine(call, call.Printer.T("opustools.text.empty", fields{"Number": s.Number}))
	} else {
		provider.PrintLine(call, call.Printer.T("opustools.text.stream", fields{"Number": s.Number, "Seconds": s.Seconds, "Channels": s.Channels, "Bitrate": s.Bitrate}))
	}
	for _, c := range s.Comments {
		name, value, _ := strings.Cut(c, "=")
		provider.PrintLine(call, call.Printer.T("opustools.text.tag", fields{"Name": i18n.Clip(name), "Value": provider.Display(value)}))
	}
}
