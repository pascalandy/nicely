package client

import (
	"context"
	"strings"
)

func (c *Client) ListVideoOutputs(ctx context.Context) (ListResult, error) {
	return c.List(ctx, "video-outputs")
}

func (c *Client) ListAudioOutputs(ctx context.Context) (ListResult, error) {
	return c.List(ctx, "audio-outputs")
}

func (c *Client) ListVideoCodecs(ctx context.Context) (ListResult, error) {
	return c.List(ctx, "video-codecs")
}

func (c *Client) ListAudioCodecs(ctx context.Context) (ListResult, error) {
	return c.List(ctx, "audio-codecs")
}

func (c *Client) ListVideoDecoders(ctx context.Context) (ListResult, error) {
	return c.List(ctx, "video-decoders")
}

func (c *Client) ListFormats(ctx context.Context) (ListResult, error) {
	return c.List(ctx, "formats")
}

func (c *Client) ListVideoFilters(ctx context.Context) (ListResult, error) {
	return c.List(ctx, "video-filters")
}

func (c *Client) ListAudioFilters(ctx context.Context) (ListResult, error) {
	return c.List(ctx, "audio-filters")
}

func (c *Client) ListAudioFilterHelp(ctx context.Context, filter string) (ListResult, error) {
	return c.ListWithFilter(ctx, "audio-filter-help", filter)
}

func (c *Client) ListProfiles(ctx context.Context) (ListResult, error) {
	return c.List(ctx, "profiles")
}

func (c *Client) ListProtocols(ctx context.Context) (ListResult, error) {
	return c.List(ctx, "protocols")
}

func (c *Client) ListProperties(ctx context.Context) (ListResult, error) {
	return c.List(ctx, "properties")
}

func (c *Client) ListScalers(ctx context.Context) (ListResult, error) {
	return c.List(ctx, "scalers")
}

func (c *Client) ListCommands(ctx context.Context) (ListResult, error) {
	return c.List(ctx, "commands")
}

func (c *Client) ListKeys(ctx context.Context) (ListResult, error) {
	return c.List(ctx, "keys")
}

func validPlainItem(kind, item string) bool {
	if kind == "protocols" {
		_, ok := strings.CutSuffix(item, "://")
		return ok && len(item) > 3
	}
	if kind == "properties" {
		for i := range len(item) {
			ch := item[i]
			ok := (ch >= 'a' && ch <= 'z') || (ch >= '0' && ch <= '9') || ch == '-' || ch == '_' || ch == '/'
			if !ok {
				return false
			}
		}
		return len(item) > 0
	}
	if kind == "profiles" || kind == "scalers" {
		name, _ := splitTwoColumns(item)
		return validFilterName(name)
	}
	return len(item) > 0
}

func parseCommands(lines []string) ([]ListItem, error) {
	var items []ListItem
	for _, raw := range lines {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			continue
		}
		name, desc := splitTwoColumns(trimmed)
		if !validFilterName(name) {
			return nil, &RuntimeError{Reason: "mpv returned malformed command name"}
		}
		if desc != "" && (!balancedBrackets(desc) || strings.IndexByte(desc, '=') < 0) {
			return nil, &RuntimeError{Reason: "mpv returned malformed command parameter syntax"}
		}
		items = append(items, ListItem{Name: name, Description: desc})
	}
	if len(items) < 20 {
		return nil, &RuntimeError{Reason: "mpv returned truncated command list"}
	}
	return items, nil
}

func balancedBrackets(s string) bool {
	depth := 0
	for i := range len(s) {
		switch s[i] {
		case '[':
			depth++
		case ']':
			depth--
			if depth < 0 {
				return false
			}
		}
	}
	return depth == 0
}

func parseKeys(lines []string) ([]ListItem, error) {
	var items []ListItem
	for _, raw := range lines {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			continue
		}
		if len(trimmed) > 64 || strings.ContainsAny(trimmed, " \t") {
			return nil, &RuntimeError{Reason: "mpv returned malformed key entry"}
		}
		items = append(items, ListItem{Name: trimmed})
	}
	if len(items) < 10 {
		return nil, &RuntimeError{Reason: "mpv returned truncated key list"}
	}
	return items, nil
}

func splitTwoColumns(s string) (string, string) {
	idx := strings.IndexAny(s, " \t")
	if idx < 0 {
		return s, ""
	}
	return s[:idx], strings.TrimSpace(s[idx:])
}
