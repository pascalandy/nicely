package client

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"time"
)

type InspectReq struct {
	Input      string
	Tracks     TrackOpts
	RawVideo   RawVideoOpts
	Common     CommonOpts
	Properties []string
}

type InspectSocketReq struct {
	Socket     string
	Properties []string
}

type TrackInfo struct {
	ID         int               `json:"id"`
	Type       string            `json:"type"`
	Codec      string            `json:"codec,omitempty"`
	CodecDesc  string            `json:"codec_desc,omitempty"`
	Lang       string            `json:"lang,omitempty"`
	Title      string            `json:"title,omitempty"`
	Default    bool              `json:"default"`
	Forced     bool              `json:"forced"`
	Selected   bool              `json:"selected"`
	External   bool              `json:"external"`
	Width      int               `json:"width,omitempty"`
	Height     int               `json:"height,omitempty"`
	FPS        float64           `json:"fps,omitempty"`
	Channels   int               `json:"channels,omitempty"`
	SampleRate int               `json:"sample_rate,omitempty"`
	Bitrate    int64             `json:"bitrate,omitempty"`
	Metadata   map[string]string `json:"metadata,omitempty"`
}

type ChapterInfo struct {
	Title string  `json:"title,omitempty"`
	Time  float64 `json:"time"`
}

type InspectResult struct {
	Filename       string            `json:"filename"`
	MediaTitle     string            `json:"media_title,omitempty"`
	FileFormat     string            `json:"file_format,omitempty"`
	FileSize       *int64            `json:"file_size,omitempty"`
	Duration       *float64          `json:"duration,omitempty"`
	Seekable       *bool             `json:"seekable,omitempty"`
	Width          *int              `json:"width,omitempty"`
	Height         *int              `json:"height,omitempty"`
	DisplayWidth   *int              `json:"display_width,omitempty"`
	DisplayHeight  *int              `json:"display_height,omitempty"`
	FPS            *float64          `json:"fps,omitempty"`
	VideoCodec     string            `json:"video_codec,omitempty"`
	AudioCodec     string            `json:"audio_codec,omitempty"`
	AudioCodecName string            `json:"audio_codec_name,omitempty"`
	PlaybackTime   *float64          `json:"playback_time,omitempty"`
	Pause          *bool             `json:"pause,omitempty"`
	Volume         *float64          `json:"volume,omitempty"`
	Fullscreen     *bool             `json:"fullscreen,omitempty"`
	Tracks         []TrackInfo       `json:"tracks"`
	Chapters       []ChapterInfo     `json:"chapters"`
	Metadata       map[string]string `json:"metadata"`
	Properties     map[string]any    `json:"properties,omitempty"`
}

// Inspect launches headless mpv with an IPC socket to read typed media metadata.
func (c *Client) Inspect(ctx context.Context, req InspectReq) (InspectResult, error) {
	if err := ValidateInputPath(req.Input, "input"); err != nil {
		return InspectResult{}, err
	}
	if len(req.Properties) > maxInspectProperties {
		return InspectResult{}, rangeError("property", 0, maxInspectProperties)
	}
	commonArgs, err := BuildCommonArgs(req.Common)
	if err != nil {
		return InspectResult{}, err
	}
	trackArgs, err := BuildTrackArgs(req.Tracks)
	if err != nil {
		return InspectResult{}, err
	}
	rawArgs, err := BuildRawVideoArgs(req.RawVideo)
	if err != nil {
		return InspectResult{}, err
	}
	sockDir, err := os.MkdirTemp("", "ncly-mpv-ipc-")
	if err != nil {
		return InspectResult{}, &RuntimeError{Reason: "could not create temporary ipc directory"}
	}
	defer func() { _ = os.RemoveAll(sockDir) }()
	sockPath := filepath.Join(sockDir, "s.sock")

	args := append(HeadlessBaseArgs(),
		"--vo=null",
		"--ao=null",
		"--pause=yes",
		"--keep-open=yes",
		"--input-ipc-server="+sockPath,
	)
	args = append(args, commonArgs...)
	args = append(args, trackArgs...)
	args = append(args, rawArgs...)
	args = append(args, "--", FileArg(req.Input))

	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	done := make(chan invokeOutcome, 1)
	go func() {
		_, runErr := c.invoke(runCtx, req.Input, modePlay, smallOutput, inspectTimeout, args...)
		done <- invokeOutcome{err: runErr}
	}()

	conn, exited, earlyErr := dialIPC(ctx, sockPath, done)
	if earlyErr != nil {
		if !exited {
			cancel()
			res := <-done
			if res.err != nil {
				return InspectResult{}, res.err
			}
		}
		return InspectResult{}, earlyErr
	}

	result, queryErr := queryInspect(ctx, conn, req.Properties, false)
	_, quitErr := conn.call([]any{"quit"})
	_ = conn.conn.Close()

	var runRes invokeOutcome
	cancelledSelf := false
	if quitErr != nil {
		grace := time.NewTimer(200 * time.Millisecond)
		select {
		case runRes = <-done:
			grace.Stop()
		case <-grace.C:
			cancelledSelf = true
			cancel()
			runRes = <-done
		}
	} else {
		runRes = <-done
	}
	if queryErr != nil {
		if runRes.err != nil && (!cancelledSelf || ctx.Err() != nil) {
			return InspectResult{}, runRes.err
		}
		return InspectResult{}, queryErr
	}
	if runRes.err != nil {
		return InspectResult{}, runRes.err
	}
	return result, nil
}

// InspectSubtitles inspects media together with external subtitle files.
func (c *Client) InspectSubtitles(ctx context.Context, req InspectReq) (InspectResult, error) {
	return c.Inspect(ctx, req)
}

// InspectRawvideo inspects a rawvideo stream with explicit demuxer geometry.
func (c *Client) InspectRawvideo(ctx context.Context, req InspectReq) (InspectResult, error) {
	return c.Inspect(ctx, req)
}

// InspectSocket reads live properties from an existing mpv JSON IPC Unix socket.
func (c *Client) InspectSocket(ctx context.Context, req InspectSocketReq) (InspectResult, error) {
	if req.Socket == "" {
		return InspectResult{}, missing("socket")
	}
	if len(req.Properties) > maxInspectProperties {
		return InspectResult{}, rangeError("property", 0, maxInspectProperties)
	}
	conn, err := openIPC(ctx, req.Socket)
	if err != nil {
		return InspectResult{}, &IPCFailedError{Reason: "could not connect to mpv ipc socket"}
	}
	defer func() { _ = conn.conn.Close() }()
	return queryInspect(ctx, conn, req.Properties, true)
}

func queryInspect(ctx context.Context, conn *ipcConn, extra []string, liveSocket bool) (InspectResult, error) {
	if err := waitInspectReady(ctx, conn, liveSocket); err != nil {
		return InspectResult{}, err
	}
	res := InspectResult{
		Tracks:   []TrackInfo{},
		Chapters: []ChapterInfo{},
		Metadata: map[string]string{},
	}
	for _, fn := range []func() error{
		func() error { return readString(conn, "filename", &res.Filename) },
		func() error { return readString(conn, "media-title", &res.MediaTitle) },
		func() error { return readString(conn, "file-format", &res.FileFormat) },
		func() error { return readInt64(conn, "file-size", &res.FileSize) },
		func() error { return readFloat(conn, "duration", &res.Duration) },
		func() error { return readBool(conn, "seekable", &res.Seekable) },
		func() error { return readInt(conn, "width", &res.Width) },
		func() error { return readInt(conn, "height", &res.Height) },
		func() error { return readInt(conn, "dwidth", &res.DisplayWidth) },
		func() error { return readInt(conn, "dheight", &res.DisplayHeight) },
		func() error { return readFloat(conn, "container-fps", &res.FPS) },
		func() error { return readString(conn, "video-codec", &res.VideoCodec) },
		func() error { return readString(conn, "audio-codec", &res.AudioCodec) },
		func() error { return readString(conn, "audio-codec-name", &res.AudioCodecName) },
	} {
		if err := fn(); err != nil {
			return InspectResult{}, err
		}
	}
	if !liveSocket && res.Filename == "" {
		return InspectResult{}, &RuntimeError{Reason: "mpv inspect returned empty filename"}
	}
	if liveSocket {
		for _, fn := range []func() error{
			func() error { return readFloat(conn, "playback-time", &res.PlaybackTime) },
			func() error { return readBool(conn, "pause", &res.Pause) },
			func() error { return readFloat(conn, "volume", &res.Volume) },
			func() error { return readBool(conn, "fullscreen", &res.Fullscreen) },
		} {
			if err := fn(); err != nil {
				return InspectResult{}, err
			}
		}
	}
	if err := readTracks(conn, &res.Tracks); err != nil {
		return InspectResult{}, err
	}
	if err := readChapters(conn, &res.Chapters); err != nil {
		return InspectResult{}, err
	}
	if err := readMetadata(conn, &res.Metadata); err != nil {
		return InspectResult{}, err
	}
	if len(extra) > 0 {
		res.Properties = make(map[string]any, len(extra))
		for _, prop := range extra {
			val, err := readDynamicProperty(conn, prop)
			if err != nil {
				return InspectResult{}, err
			}
			res.Properties[prop] = val
		}
	}
	return res, nil
}

func waitInspectReady(ctx context.Context, conn *ipcConn, liveSocket bool) error {
	if liveSocket {
		return nil
	}
	wait := 15 * time.Millisecond
	for attempt := range maxIPCReadyAttempts {
		_, ipcErr, err := conn.getProperty("file-format")
		if err != nil {
			return err
		}
		if ipcErr == "success" {
			return nil
		}
		if attempt == maxIPCReadyAttempts-1 {
			break
		}
		timer := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			timer.Stop()
			return &IPCFailedError{Reason: "cancelled while loading media"}
		case <-timer.C:
		}
		wait = min(wait*2, 250*time.Millisecond)
	}
	return &InvalidMediaError{Reason: "mpv did not finish loading media"}
}

func readDynamicProperty(conn *ipcConn, prop string) (any, error) {
	raw, ipcErr, err := conn.getProperty(prop)
	if err != nil {
		return nil, err
	}
	if ipcErr != "success" {
		return nil, &IPCFailedError{Reason: "mpv ipc property " + prop + ": " + ipcErr}
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var val any
	if err := dec.Decode(&val); err != nil {
		return nil, &RuntimeError{Reason: "mpv returned malformed ipc property"}
	}
	return val, nil
}
