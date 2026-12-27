package client

import "context"

type EncodeReq struct {
	Input          string
	Output         string
	Opts           EncodeOpts
	AllowOverwrite bool
}

type EncodeResult struct {
	Output string `json:"output"`
	Bytes  int64  `json:"bytes"`
}

func (c *Client) Encode(ctx context.Context, req EncodeReq) (EncodeResult, error) {
	if err := ValidateInputSource(req.Input, "input"); err != nil {
		return EncodeResult{}, err
	}
	if err := ValidateDistinctPaths(req.Input, req.Output, "output"); err != nil {
		return EncodeResult{}, err
	}
	optArgs, err := BuildEncodeArgs(req.Opts)
	if err != nil {
		return EncodeResult{}, err
	}
	staged, err := stageOutput(req.Output)
	if err != nil {
		return EncodeResult{}, err
	}
	defer staged.cleanup()
	args := append([]string{"--input", req.Input, "--output", staged.path}, optArgs...)
	if _, err := c.invoke(ctx, req.Input, modeEncode, discardStdout, args...); err != nil {
		return EncodeResult{}, err
	}
	size, err := staged.publish(ctx, req.AllowOverwrite)
	if err != nil {
		return EncodeResult{}, err
	}
	return EncodeResult{Output: req.Output, Bytes: size}, nil
}
