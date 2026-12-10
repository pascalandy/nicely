package client

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"strings"
	"time"
)

func waitInspectReady(ctx context.Context, conn *ipcConn, liveSocket bool) error {
	if liveSocket {
		return nil
	}
	_, ipcErr, err := conn.getProperty("file-format")
	if err != nil {
		return err
	}
	if ipcErr == "success" {
		return nil
	}
	id, err := conn.writeCommand([]any{"observe_property", 1, "file-format"})
	if err != nil {
		return err
	}
	stop := context.AfterFunc(ctx, func() { _ = conn.conn.SetReadDeadline(time.Now()) })
	defer stop()
	if err := conn.conn.SetReadDeadline(conn.overallDeadline); err != nil {
		return &IPCFailedError{Reason: "could not set ipc deadline"}
	}
	for range maxIPCMessages {
		line, err := conn.reader.ReadString('\n')
		if err != nil {
			if ctx.Err() != nil {
				return &IPCFailedError{Reason: "cancelled while loading media"}
			}
			var netErr net.Error
			if errors.As(err, &netErr) && netErr.Timeout() {
				return &IPCFailedError{Reason: "timed out waiting for mpv to load media"}
			}
			return &IPCFailedError{Reason: "mpv closed ipc socket before media loaded"}
		}
		clean := strings.ToValidUTF8(strings.TrimSpace(line), "\uFFFD")
		if clean == "" {
			continue
		}
		var ev ipcResponse
		if err := json.Unmarshal([]byte(clean), &ev); err != nil {
			return &RuntimeError{Reason: "mpv returned malformed ipc json"}
		}
		if ev.RequestID == id {
			if ev.Error != "success" {
				return &IPCFailedError{Reason: "mpv ipc observe_property file-format: " + ev.Error}
			}
			continue
		}
		switch ev.Event {
		case "property-change":
			if ev.Name == "file-format" && !isNullJSON(ev.Data) {
				_, _ = conn.call([]any{"unobserve_property", 1})
				return nil
			}
		case "file-loaded":
			_, ipcErr, err := conn.getProperty("file-format")
			if err != nil {
				return err
			}
			if ipcErr == "success" {
				_, _ = conn.call([]any{"unobserve_property", 1})
				return nil
			}
		case "end-file":
			if ev.Reason == "error" {
				return &InvalidMediaError{Reason: "mpv failed to load media"}
			}
		}
	}
	return &IPCFailedError{Reason: "exceeded ipc message limit waiting for media load"}
}
