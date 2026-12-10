package client

import "context"

// FormatEntry describes one ffmpeg container format or device.
type FormatEntry struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Demux       bool   `json:"demux"`
	Mux         bool   `json:"mux"`
	Device      bool   `json:"device"`
}

// CodecEntry describes one ffmpeg codec, encoder, or decoder.
type CodecEntry struct {
	Name         string `json:"name"`
	Description  string `json:"description"`
	MediaType    string `json:"media_type"`
	Decode       bool   `json:"decode,omitempty"`
	Encode       bool   `json:"encode,omitempty"`
	IntraOnly    bool   `json:"intra_only,omitempty"`
	Lossy        bool   `json:"lossy,omitempty"`
	Lossless     bool   `json:"lossless,omitempty"`
	FrameThreads bool   `json:"frame_threads,omitempty"`
	SliceThreads bool   `json:"slice_threads,omitempty"`
	Experimental bool   `json:"experimental,omitempty"`
}

// FilterEntry describes one compiled libavfilter filter.
type FilterEntry struct {
	Name         string `json:"name"`
	IO           string `json:"io"`
	Description  string `json:"description"`
	Timeline     bool   `json:"timeline"`
	SliceThreads bool   `json:"slice_threads"`
}

// PixelFormatEntry describes one supported pixel format.
type PixelFormatEntry struct {
	Name         string `json:"name"`
	Input        bool   `json:"input"`
	Output       bool   `json:"output"`
	Hardware     bool   `json:"hardware"`
	Paletted     bool   `json:"paletted"`
	Bitstream    bool   `json:"bitstream"`
	Components   int    `json:"components"`
	BitsPerPixel int    `json:"bits_per_pixel"`
	BitDepths    string `json:"bit_depths"`
}

// SampleFormatEntry describes one supported audio sample format.
type SampleFormatEntry struct {
	Name  string `json:"name"`
	Depth int    `json:"depth"`
}

// ChannelEntry describes an individual audio channel.
type ChannelEntry struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

// ChannelLayoutEntry describes a standard audio channel layout.
type ChannelLayoutEntry struct {
	Name          string `json:"name"`
	Decomposition string `json:"decomposition"`
}

// ChannelLayoutsResult holds channels and standard layouts from -layouts.
type ChannelLayoutsResult struct {
	Channels []ChannelEntry       `json:"channels"`
	Layouts  []ChannelLayoutEntry `json:"layouts"`
}

// ProtocolsResult holds input and output protocol names from -protocols.
type ProtocolsResult struct {
	Input  []string `json:"input"`
	Output []string `json:"output"`
}

// ColorEntry describes one named color from -colors.
type ColorEntry struct {
	Name string `json:"name"`
	Hex  string `json:"hex"`
}

// DeviceEndpoint describes an auto-detected source or sink endpoint.
type DeviceEndpoint struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Default     bool   `json:"default"`
}

// ListFormats runs ffmpeg -formats and parses the table.
func (c *Client) ListFormats(ctx context.Context) ([]FormatEntry, error) {
	return c.queryFormats(ctx, "-formats", false)
}

// ListMuxers runs ffmpeg -muxers and parses the table.
func (c *Client) ListMuxers(ctx context.Context) ([]FormatEntry, error) {
	return c.queryFormats(ctx, "-muxers", false)
}

// ListDemuxers runs ffmpeg -demuxers and parses the table.
func (c *Client) ListDemuxers(ctx context.Context) ([]FormatEntry, error) {
	return c.queryFormats(ctx, "-demuxers", false)
}

// ListDevices runs ffmpeg -devices and parses the table.
func (c *Client) ListDevices(ctx context.Context) ([]FormatEntry, error) {
	return c.queryFormats(ctx, "-devices", true)
}

func (c *Client) queryFormats(ctx context.Context, flag string, devices bool) ([]FormatEntry, error) {
	raw, err := c.execRaw(ctx, runSpec{
		mode: modeNormal, output: largeOutput,
		args: []string{"-nostdin", "-hide_banner", flag},
	})
	if err != nil {
		return nil, err
	}
	return parseFormats(string(raw.stdout), devices)
}

// ListCodecs runs ffmpeg -codecs and parses the table.
func (c *Client) ListCodecs(ctx context.Context) ([]CodecEntry, error) {
	raw, err := c.execRaw(ctx, runSpec{
		mode: modeNormal, output: largeOutput,
		args: []string{"-nostdin", "-hide_banner", "-codecs"},
	})
	if err != nil {
		return nil, err
	}
	return parseCodecs(string(raw.stdout))
}

// ListEncoders runs ffmpeg -encoders and parses the table.
func (c *Client) ListEncoders(ctx context.Context) ([]CodecEntry, error) {
	return c.queryCodecsKind(ctx, "-encoders", true)
}

// ListDecoders runs ffmpeg -decoders and parses the table.
func (c *Client) ListDecoders(ctx context.Context) ([]CodecEntry, error) {
	return c.queryCodecsKind(ctx, "-decoders", false)
}

func (c *Client) queryCodecsKind(ctx context.Context, flag string, encoder bool) ([]CodecEntry, error) {
	raw, err := c.execRaw(ctx, runSpec{
		mode: modeNormal, output: largeOutput,
		args: []string{"-nostdin", "-hide_banner", flag},
	})
	if err != nil {
		return nil, err
	}
	return parseEncodersDecoders(string(raw.stdout), encoder)
}

// ListFilters runs ffmpeg -filters and parses the table.
func (c *Client) ListFilters(ctx context.Context) ([]FilterEntry, error) {
	raw, err := c.execRaw(ctx, runSpec{
		mode: modeNormal, output: largeOutput,
		args: []string{"-nostdin", "-hide_banner", "-filters"},
	})
	if err != nil {
		return nil, err
	}
	return parseFilters(string(raw.stdout))
}

// ListPixelFormats runs ffmpeg -pix_fmts and parses the table.
func (c *Client) ListPixelFormats(ctx context.Context) ([]PixelFormatEntry, error) {
	raw, err := c.execRaw(ctx, runSpec{
		mode: modeNormal, output: largeOutput,
		args: []string{"-nostdin", "-hide_banner", "-pix_fmts"},
	})
	if err != nil {
		return nil, err
	}
	return parsePixelFormats(string(raw.stdout))
}

// ListSampleFormats runs ffmpeg -sample_fmts and parses the table.
func (c *Client) ListSampleFormats(ctx context.Context) ([]SampleFormatEntry, error) {
	raw, err := c.execRaw(ctx, runSpec{
		mode: modeNormal, output: smallOutput,
		args: []string{"-nostdin", "-hide_banner", "-sample_fmts"},
	})
	if err != nil {
		return nil, err
	}
	return parseSampleFormats(string(raw.stdout))
}

// ListChannelLayouts runs ffmpeg -layouts and parses channels and layouts.
func (c *Client) ListChannelLayouts(ctx context.Context) (ChannelLayoutsResult, error) {
	raw, err := c.execRaw(ctx, runSpec{
		mode: modeNormal, output: smallOutput,
		args: []string{"-nostdin", "-hide_banner", "-layouts"},
	})
	if err != nil {
		return ChannelLayoutsResult{}, err
	}
	return parseChannelLayouts(string(raw.stdout))
}

// ListBitstreamFilters runs ffmpeg -bsfs and parses filter names.
func (c *Client) ListBitstreamFilters(ctx context.Context) ([]string, error) {
	raw, err := c.execRaw(ctx, runSpec{
		mode: modeNormal, output: smallOutput,
		args: []string{"-nostdin", "-hide_banner", "-bsfs"},
	})
	if err != nil {
		return nil, err
	}
	return parseSimpleList(string(raw.stdout), "Bitstream filters:", "bitstream filters")
}

// ListProtocols runs ffmpeg -protocols and parses input and output lists.
func (c *Client) ListProtocols(ctx context.Context) (ProtocolsResult, error) {
	raw, err := c.execRaw(ctx, runSpec{
		mode: modeNormal, output: smallOutput,
		args: []string{"-nostdin", "-hide_banner", "-protocols"},
	})
	if err != nil {
		return ProtocolsResult{}, err
	}
	return parseProtocols(string(raw.stdout))
}

// ListDispositions runs ffmpeg -dispositions and parses disposition names.
func (c *Client) ListDispositions(ctx context.Context) ([]string, error) {
	raw, err := c.execRaw(ctx, runSpec{
		mode: modeNormal, output: smallOutput,
		args: []string{"-nostdin", "-hide_banner", "-dispositions"},
	})
	if err != nil {
		return nil, err
	}
	return parseDispositions(string(raw.stdout))
}

// ListColors runs ffmpeg -colors and parses named colors.
func (c *Client) ListColors(ctx context.Context) ([]ColorEntry, error) {
	raw, err := c.execRaw(ctx, runSpec{
		mode: modeNormal, output: smallOutput,
		args: []string{"-nostdin", "-hide_banner", "-colors"},
	})
	if err != nil {
		return nil, err
	}
	return parseColors(string(raw.stdout))
}

// ListHWAccels runs ffmpeg -hwaccels and parses acceleration methods.
func (c *Client) ListHWAccels(ctx context.Context) ([]string, error) {
	raw, err := c.execRaw(ctx, runSpec{
		mode: modeNormal, output: smallOutput,
		args: []string{"-nostdin", "-hide_banner", "-hwaccels"},
	})
	if err != nil {
		return nil, err
	}
	return parseSimpleList(string(raw.stdout), "Hardware acceleration methods:", "hwaccels")
}

// ListSources runs ffmpeg -sources <device> and parses endpoints.
func (c *Client) ListSources(ctx context.Context, device string) ([]DeviceEndpoint, error) {
	return c.queryEndpoints(ctx, "-sources", device, "Auto-detected sources for ")
}

// ListSinks runs ffmpeg -sinks <device> and parses endpoints.
func (c *Client) ListSinks(ctx context.Context, device string) ([]DeviceEndpoint, error) {
	return c.queryEndpoints(ctx, "-sinks", device, "Auto-detected sinks for ")
}

func (c *Client) queryEndpoints(ctx context.Context, flag, device, prefix string) ([]DeviceEndpoint, error) {
	if device == "" {
		return nil, missing("device")
	}
	raw, err := c.execRaw(ctx, runSpec{
		mode: modeDeviceEndpoints, output: smallOutput,
		args: []string{"-nostdin", "-hide_banner", flag, device},
	})
	if err != nil {
		return nil, err
	}
	return parseDeviceEndpoints(string(raw.stdout), prefix)
}
