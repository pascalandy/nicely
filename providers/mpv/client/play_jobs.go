package client

import "context"

// PlayHeadless plays media with explicit video and audio output drivers.
func (c *Client) PlayHeadless(ctx context.Context, req PlayReq) (PlayResult, error) {
	return c.Play(ctx, req)
}

// PlayFullscreen plays media with fullscreen requested.
func (c *Client) PlayFullscreen(ctx context.Context, req PlayReq) (PlayResult, error) {
	req.Fullscreen = true
	return c.Play(ctx, req)
}

// PlayNoAudio plays media with audio disabled.
func (c *Client) PlayNoAudio(ctx context.Context, req PlayReq) (PlayResult, error) {
	req.NoAudio = true
	return c.Play(ctx, req)
}

// PlayNoVideo plays media with video disabled.
func (c *Client) PlayNoVideo(ctx context.Context, req PlayReq) (PlayResult, error) {
	req.NoVideo = true
	return c.Play(ctx, req)
}

// PlayRange plays a bounded start-to-end range.
func (c *Client) PlayRange(ctx context.Context, req PlayReq) (PlayResult, error) {
	return c.Play(ctx, req)
}

// PlayLengthFrames plays a start/length/frames bounded slice.
func (c *Client) PlayLengthFrames(ctx context.Context, req PlayReq) (PlayResult, error) {
	return c.Play(ctx, req)
}

// PlaySubtitle plays media with external subtitle files.
func (c *Client) PlaySubtitle(ctx context.Context, req PlayReq) (PlayResult, error) {
	return c.Play(ctx, req)
}

// PlayPlaylist plays a playlist file.
func (c *Client) PlayPlaylist(ctx context.Context, req PlayReq) (PlayResult, error) {
	return c.Play(ctx, req)
}

// PlayPlaylistStart plays inputs or a playlist starting at an explicit entry index.
func (c *Client) PlayPlaylistStart(ctx context.Context, req PlayReq) (PlayResult, error) {
	return c.Play(ctx, req)
}

// PlayPlaylistUnsafe plays a playlist with unsafe protocol entries allowed.
func (c *Client) PlayPlaylistUnsafe(ctx context.Context, req PlayReq) (PlayResult, error) {
	req.LoadUnsafePlaylists = true
	return c.Play(ctx, req)
}

// PlayPlaylistScoped plays a playlist scoped inside mpv per-file option braces.
func (c *Client) PlayPlaylistScoped(ctx context.Context, req PlayReq) (PlayResult, error) {
	req.ScopePlaylist = true
	return c.Play(ctx, req)
}

// PlayStdin plays media streamed over standard input.
func (c *Client) PlayStdin(ctx context.Context, req PlayReq) (PlayResult, error) {
	req.Stdin = true
	return c.Play(ctx, req)
}

// PlayTitle plays media with a custom window title.
func (c *Client) PlayTitle(ctx context.Context, req PlayReq) (PlayResult, error) {
	return c.Play(ctx, req)
}

// PlayVideoFilter plays media through a video filter chain.
func (c *Client) PlayVideoFilter(ctx context.Context, req PlayReq) (PlayResult, error) {
	return c.Play(ctx, req)
}

// PlayVideoFilterSws plays media through a video filter chain with zimg scaler toggle.
func (c *Client) PlayVideoFilterSws(ctx context.Context, req PlayReq) (PlayResult, error) {
	return c.Play(ctx, req)
}

// PlayAudioFilter plays media through an audio filter chain.
func (c *Client) PlayAudioFilter(ctx context.Context, req PlayReq) (PlayResult, error) {
	return c.Play(ctx, req)
}

// PlayAudioFilterSpeed plays media with an audio filter chain and playback speed.
func (c *Client) PlayAudioFilterSpeed(ctx context.Context, req PlayReq) (PlayResult, error) {
	return c.Play(ctx, req)
}

// PlayAudioTrack plays media with an explicit audio track selector.
func (c *Client) PlayAudioTrack(ctx context.Context, req PlayReq) (PlayResult, error) {
	return c.Play(ctx, req)
}

// PlayAudioLanguage plays media with preferred audio languages.
func (c *Client) PlayAudioLanguage(ctx context.Context, req PlayReq) (PlayResult, error) {
	return c.Play(ctx, req)
}

// PlaySubtitleLanguage plays media with preferred subtitle languages.
func (c *Client) PlaySubtitleLanguage(ctx context.Context, req PlayReq) (PlayResult, error) {
	return c.Play(ctx, req)
}

// PlayProfileUntimed plays media with a named profile and untimed output.
func (c *Client) PlayProfileUntimed(ctx context.Context, req PlayReq) (PlayResult, error) {
	req.Untimed = true
	return c.Play(ctx, req)
}

// PlayHwdec plays media with hardware decoding and codec selection.
func (c *Client) PlayHwdec(ctx context.Context, req PlayReq) (PlayResult, error) {
	return c.Play(ctx, req)
}

// PlayKeepOpen plays media with an explicit keep-open setting.
func (c *Client) PlayKeepOpen(ctx context.Context, req PlayReq) (PlayResult, error) {
	return c.Play(ctx, req)
}

// PlayRawvideo plays a rawvideo stream with explicit demuxer dimensions.
func (c *Client) PlayRawvideo(ctx context.Context, req PlayReq) (PlayResult, error) {
	return c.Play(ctx, req)
}

// PlayHTTPHeaders plays an HTTP media URL with custom request headers.
func (c *Client) PlayHTTPHeaders(ctx context.Context, req PlayReq) (PlayResult, error) {
	return c.Play(ctx, req)
}

// PlayIPCServer plays media while exposing a JSON IPC Unix socket.
func (c *Client) PlayIPCServer(ctx context.Context, req PlayReq) (PlayResult, error) {
	return c.Play(ctx, req)
}
