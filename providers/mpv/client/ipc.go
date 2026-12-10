package client

import (
	"bufio"
	"context"
	"encoding/json"
	"net"
	"strings"
	"time"
)

const (
	maxIPCAttempts      = 10
	maxIPCReadyAttempts = 10
	maxIPCMessages      = 256
	ipcIOTimeout        = 5 * time.Second
)

type invokeOutcome struct {
	err error
}

type ipcRequest struct {
	Command   []any `json:"command"`
	RequestID int   `json:"request_id"`
}

type ipcResponse struct {
	Data      json.RawMessage `json:"data"`
	Error     string          `json:"error"`
	RequestID int             `json:"request_id"`
	Event     string          `json:"event"`
}

type ipcConn struct {
	conn   net.Conn
	reader *bufio.Reader
	nextID int
}

func dialIPC(ctx context.Context, sockPath string, done <-chan invokeOutcome) (*ipcConn, bool, error) {
	wait := 15 * time.Millisecond
	for attempt := range maxIPCAttempts {
		if conn, err := openIPC(sockPath); err == nil {
			return conn, false, nil
		}
		if attempt == maxIPCAttempts-1 {
			break
		}
		timer := time.NewTimer(wait)
		select {
		case res := <-done:
			timer.Stop()
			if res.err != nil {
				return nil, true, res.err
			}
			return nil, true, &IPCFailedError{Reason: "mpv exited before opening ipc socket"}
		case <-ctx.Done():
			timer.Stop()
			return nil, false, &IPCFailedError{Reason: "cancelled while waiting for mpv ipc socket"}
		case <-timer.C:
		}
		wait = min(wait*2, 400*time.Millisecond)
	}
	return nil, false, &IPCFailedError{Reason: "timed out waiting for mpv ipc socket"}
}

func openIPC(sockPath string) (*ipcConn, error) {
	conn, err := net.DialTimeout("unix", sockPath, ipcIOTimeout)
	if err != nil {
		return nil, err
	}
	return &ipcConn{conn: conn, reader: bufio.NewReader(conn), nextID: 1}, nil
}

func (c *ipcConn) call(command []any) (ipcResponse, error) {
	id := c.nextID
	c.nextID++
	payload, err := json.Marshal(ipcRequest{Command: command, RequestID: id})
	if err != nil {
		return ipcResponse{}, &RuntimeError{Reason: "could not encode mpv ipc request"}
	}
	payload = append(payload, '\n')
	if err := c.conn.SetDeadline(time.Now().Add(ipcIOTimeout)); err != nil {
		return ipcResponse{}, &IPCFailedError{Reason: "could not set ipc deadline"}
	}
	if _, err := c.conn.Write(payload); err != nil {
		return ipcResponse{}, &IPCFailedError{Reason: "could not write mpv ipc request"}
	}
	for range maxIPCMessages {
		line, err := c.reader.ReadString('\n')
		if err != nil {
			return ipcResponse{}, &IPCFailedError{Reason: "could not read mpv ipc response"}
		}
		clean := strings.ToValidUTF8(strings.TrimSpace(line), "\uFFFD")
		if clean == "" {
			continue
		}
		var resp ipcResponse
		if err := json.Unmarshal([]byte(clean), &resp); err != nil {
			return ipcResponse{}, &RuntimeError{Reason: "mpv returned malformed ipc json"}
		}
		if resp.Event != "" {
			continue
		}
		if resp.RequestID == id {
			return resp, nil
		}
	}
	return ipcResponse{}, &IPCFailedError{Reason: "exceeded ipc message limit waiting for reply"}
}

func (c *ipcConn) getProperty(name string) (json.RawMessage, string, error) {
	resp, err := c.call([]any{"get_property", name})
	if err != nil {
		return nil, "", err
	}
	return resp.Data, resp.Error, nil
}

func readString(conn *ipcConn, prop string, dst *string) {
	if raw, ipcErr, err := conn.getProperty(prop); err == nil && ipcErr == "success" {
		_ = json.Unmarshal(raw, dst)
	}
}

func readInt(conn *ipcConn, prop string, dst **int) {
	if raw, ipcErr, err := conn.getProperty(prop); err == nil && ipcErr == "success" {
		var v int
		if json.Unmarshal(raw, &v) == nil {
			*dst = &v
		}
	}
}

func readInt64(conn *ipcConn, prop string, dst **int64) {
	if raw, ipcErr, err := conn.getProperty(prop); err == nil && ipcErr == "success" {
		var v int64
		if json.Unmarshal(raw, &v) == nil {
			*dst = &v
		}
	}
}

func readFloat(conn *ipcConn, prop string, dst **float64) {
	if raw, ipcErr, err := conn.getProperty(prop); err == nil && ipcErr == "success" {
		var v float64
		if json.Unmarshal(raw, &v) == nil {
			*dst = &v
		}
	}
}

func readBool(conn *ipcConn, prop string, dst **bool) {
	if raw, ipcErr, err := conn.getProperty(prop); err == nil && ipcErr == "success" {
		var v bool
		if json.Unmarshal(raw, &v) == nil {
			*dst = &v
		}
	}
}

func readTracks(conn *ipcConn, dst *[]TrackInfo) error {
	raw, ipcErr, err := conn.getProperty("track-list")
	if err != nil {
		return err
	}
	if ipcErr != "success" || len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	var items []struct {
		ID         int               `json:"id"`
		Type       string            `json:"type"`
		Codec      string            `json:"codec"`
		CodecDesc  string            `json:"codec-desc"`
		Lang       string            `json:"lang"`
		Title      string            `json:"title"`
		Default    bool              `json:"default"`
		Forced     bool              `json:"forced"`
		Selected   bool              `json:"selected"`
		External   bool              `json:"external"`
		Width      int               `json:"demux-w"`
		Height     int               `json:"demux-h"`
		FPS        float64           `json:"demux-fps"`
		Channels   int               `json:"demux-channel-count"`
		SampleRate int               `json:"demux-samplerate"`
		Bitrate    int64             `json:"demux-bitrate"`
		Metadata   map[string]string `json:"metadata"`
	}
	if err := json.Unmarshal(raw, &items); err != nil {
		return &RuntimeError{Reason: "mpv returned malformed track-list"}
	}
	tracks := make([]TrackInfo, 0, len(items))
	for _, it := range items {
		tracks = append(tracks, TrackInfo{
			ID: it.ID, Type: it.Type, Codec: it.Codec, CodecDesc: it.CodecDesc,
			Lang: it.Lang, Title: it.Title, Default: it.Default, Forced: it.Forced,
			Selected: it.Selected, External: it.External, Width: it.Width, Height: it.Height,
			FPS: it.FPS, Channels: it.Channels, SampleRate: it.SampleRate,
			Bitrate: it.Bitrate, Metadata: it.Metadata,
		})
	}
	*dst = tracks
	return nil
}

func readChapters(conn *ipcConn, dst *[]ChapterInfo) error {
	raw, ipcErr, err := conn.getProperty("chapter-list")
	if err != nil {
		return err
	}
	if ipcErr != "success" || len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	var chapters []ChapterInfo
	if err := json.Unmarshal(raw, &chapters); err != nil {
		return &RuntimeError{Reason: "mpv returned malformed chapter-list"}
	}
	*dst = chapters
	return nil
}

func readMetadata(conn *ipcConn, dst *map[string]string) {
	raw, ipcErr, err := conn.getProperty("metadata")
	if err != nil || ipcErr != "success" || len(raw) == 0 || string(raw) == "null" {
		return
	}
	var m map[string]string
	if json.Unmarshal(raw, &m) == nil && m != nil {
		*dst = m
	}
}
