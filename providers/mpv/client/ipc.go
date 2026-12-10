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
	maxIPCAttempts       = 10
	maxIPCMessages       = 256
	maxInspectProperties = 64
	ipcIOTimeout         = 5 * time.Second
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
	Name      string          `json:"name"`
	Reason    string          `json:"reason"`
}

type ipcConn struct {
	conn            net.Conn
	reader          *bufio.Reader
	nextID          int
	overallDeadline time.Time
}

func dialIPC(ctx context.Context, sockPath string, done <-chan invokeOutcome) (*ipcConn, bool, error) {
	wait := 15 * time.Millisecond
	for attempt := range maxIPCAttempts {
		if conn, err := openIPC(ctx, sockPath); err == nil {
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

func openIPC(ctx context.Context, sockPath string) (*ipcConn, error) {
	overall := time.Now().Add(inspectTimeout)
	if ctxDeadline, ok := ctx.Deadline(); ok && ctxDeadline.Before(overall) {
		overall = ctxDeadline
	}
	dialer := net.Dialer{Timeout: min(ipcIOTimeout, max(time.Until(overall), time.Millisecond))}
	conn, err := dialer.DialContext(ctx, "unix", sockPath)
	if err != nil {
		return nil, err
	}
	return &ipcConn{
		conn:            conn,
		reader:          bufio.NewReader(conn),
		nextID:          1,
		overallDeadline: overall,
	}, nil
}

func (c *ipcConn) writeCommand(command []any) (int, error) {
	now := time.Now()
	if !c.overallDeadline.IsZero() && !now.Before(c.overallDeadline) {
		return 0, &IPCFailedError{Reason: "exceeded overall ipc inspection deadline"}
	}
	id := c.nextID
	c.nextID++
	payload, err := json.Marshal(ipcRequest{Command: command, RequestID: id})
	if err != nil {
		return 0, &RuntimeError{Reason: "could not encode mpv ipc request"}
	}
	payload = append(payload, '\n')
	stepDeadline := now.Add(ipcIOTimeout)
	if !c.overallDeadline.IsZero() && c.overallDeadline.Before(stepDeadline) {
		stepDeadline = c.overallDeadline
	}
	if err := c.conn.SetDeadline(stepDeadline); err != nil {
		return 0, &IPCFailedError{Reason: "could not set ipc deadline"}
	}
	if _, err := c.conn.Write(payload); err != nil {
		return 0, &IPCFailedError{Reason: "could not write mpv ipc request"}
	}
	return id, nil
}

func (c *ipcConn) call(command []any) (ipcResponse, error) {
	id, err := c.writeCommand(command)
	if err != nil {
		return ipcResponse{}, err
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

func isNullJSON(raw json.RawMessage) bool {
	return len(raw) == 0 || string(raw) == "null"
}

func readString(conn *ipcConn, prop string, dst *string) error {
	raw, ipcErr, err := conn.getProperty(prop)
	if err != nil {
		return err
	}
	if ipcErr != "success" || isNullJSON(raw) {
		return nil
	}
	if err := json.Unmarshal(raw, dst); err != nil {
		return &RuntimeError{Reason: "mpv returned malformed string property " + prop}
	}
	return nil
}

func readInt(conn *ipcConn, prop string, dst **int) error {
	raw, ipcErr, err := conn.getProperty(prop)
	if err != nil {
		return err
	}
	if ipcErr != "success" || isNullJSON(raw) {
		return nil
	}
	var v int
	if err := json.Unmarshal(raw, &v); err != nil {
		return &RuntimeError{Reason: "mpv returned malformed integer property " + prop}
	}
	*dst = &v
	return nil
}

func readInt64(conn *ipcConn, prop string, dst **int64) error {
	raw, ipcErr, err := conn.getProperty(prop)
	if err != nil {
		return err
	}
	if ipcErr != "success" || isNullJSON(raw) {
		return nil
	}
	var v int64
	if err := json.Unmarshal(raw, &v); err != nil {
		return &RuntimeError{Reason: "mpv returned malformed int64 property " + prop}
	}
	*dst = &v
	return nil
}

func readFloat(conn *ipcConn, prop string, dst **float64) error {
	raw, ipcErr, err := conn.getProperty(prop)
	if err != nil {
		return err
	}
	if ipcErr != "success" || isNullJSON(raw) {
		return nil
	}
	var v float64
	if err := json.Unmarshal(raw, &v); err != nil {
		return &RuntimeError{Reason: "mpv returned malformed float property " + prop}
	}
	*dst = &v
	return nil
}

func readBool(conn *ipcConn, prop string, dst **bool) error {
	raw, ipcErr, err := conn.getProperty(prop)
	if err != nil {
		return err
	}
	if ipcErr != "success" || isNullJSON(raw) {
		return nil
	}
	var v bool
	if err := json.Unmarshal(raw, &v); err != nil {
		return &RuntimeError{Reason: "mpv returned malformed boolean property " + prop}
	}
	*dst = &v
	return nil
}

func readTracks(conn *ipcConn, dst *[]TrackInfo) error {
	raw, ipcErr, err := conn.getProperty("track-list")
	if err != nil {
		return err
	}
	if ipcErr != "success" || isNullJSON(raw) {
		return nil
	}
	var items []struct {
		ID         *int              `json:"id"`
		Type       *string           `json:"type"`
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
		if it.ID == nil || *it.ID <= 0 || it.Type == nil || *it.Type == "" {
			return &RuntimeError{Reason: "mpv returned track missing id or type"}
		}
		tracks = append(tracks, TrackInfo{
			ID: *it.ID, Type: *it.Type, Codec: it.Codec, CodecDesc: it.CodecDesc,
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
	if ipcErr != "success" || isNullJSON(raw) {
		return nil
	}
	var rawChapters []struct {
		Title string   `json:"title"`
		Time  *float64 `json:"time"`
	}
	if err := json.Unmarshal(raw, &rawChapters); err != nil {
		return &RuntimeError{Reason: "mpv returned malformed chapter-list"}
	}
	chapters := make([]ChapterInfo, 0, len(rawChapters))
	for _, ch := range rawChapters {
		if ch.Time == nil {
			return &RuntimeError{Reason: "mpv returned chapter missing time"}
		}
		chapters = append(chapters, ChapterInfo{Title: ch.Title, Time: *ch.Time})
	}
	*dst = chapters
	return nil
}

func readMetadata(conn *ipcConn, dst *map[string]string) error {
	raw, ipcErr, err := conn.getProperty("metadata")
	if err != nil {
		return err
	}
	if ipcErr != "success" || isNullJSON(raw) {
		return nil
	}
	var m map[string]string
	if err := json.Unmarshal(raw, &m); err != nil {
		return &RuntimeError{Reason: "mpv returned malformed metadata"}
	}
	if m != nil {
		*dst = m
	}
	return nil
}
