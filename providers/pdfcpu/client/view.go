package client

import (
	"encoding/json"
	"slices"
	"strings"
)

// Setting reads pagelayout or pagemode. It gives an empty text when the PDF does not set one.
func (c *Client) Setting(path, command string) (string, error) {
	d, err := c.Open(path)
	if err != nil {
		return "", err
	}
	return c.setting(d, command)
}

func (c *Client) setting(d Doc, command string) (string, error) {
	r, err := c.must(d.Path, line([]string{command, "list"}, nil, d.link)...)
	if err != nil {
		return "", err
	}
	text := strings.TrimSpace(string(r.stdout))
	switch {
	case strings.HasPrefix(text, "No page "):
		return "", nil
	case text == "" || strings.ContainsAny(text, " \n"):
		return "", broken("pdfcpu " + command + " list")
	}
	return text, nil
}

// Set writes pagelayout or pagemode. An empty value drops the setting.
func (c *Client) Set(e Edit, command, value string) (Written, error) {
	return c.edit(e.Target, e.Source, nil, func(d Doc, out string) ([]string, error) {
		if value == "" {
			return line([]string{command, "reset"}, nil, d.link, out), nil
		}
		return line([]string{command, "set"}, nil, d.link, value, out), nil
	}, func(w *Written) error {
		got, err := c.setting(w.Doc, command)
		if err != nil {
			return err
		}
		if got != value {
			return broken("setting of the new PDF")
		}
		w.Facts["set"] = got != ""
		return samePages(w)
	})
}

// Preferences reads the viewer preferences. All adds the default values.
func (c *Client) Preferences(path string, all bool) (map[string]any, error) {
	d, err := c.Open(path)
	if err != nil {
		return nil, err
	}
	return c.preferences(d, all)
}

func (c *Client) preferences(d Doc, all bool) (map[string]any, error) {
	flags := []string{"--json"}
	if all {
		flags = append(flags, "--all")
	}
	r, err := c.must(d.Path, line([]string{"viewerpref", "list"}, flags, d.link)...)
	if err != nil {
		return nil, err
	}
	var answer map[string]json.RawMessage
	found := map[string]any{}
	if err := json.Unmarshal(r.stdout, &answer); err != nil || answer["viewerPreferences"] == nil || json.Unmarshal(answer["viewerPreferences"], &found) != nil {
		return nil, broken("pdfcpu viewerpref list")
	}
	if found == nil {
		found = map[string]any{}
	}
	return found, nil
}

// SetPreferences writes the viewer preferences of a JSON file.
// The help shows them under the key viewerPreferences, but pdfcpu then exits 0 and sets nothing.
// So the client takes them out of that key, and compares the names afterward.
func (c *Client) SetPreferences(e Edit, data string) (Written, error) {
	want := map[string]any{}
	if err := readJSON(data, &want); err != nil {
		return Written{}, err
	}
	for name, value := range want {
		if inner, ok := value.(map[string]any); ok && strings.EqualFold(name, "viewerPreferences") {
			want = inner
		}
	}
	text, err := json.Marshal(want)
	if err != nil || len(want) == 0 || len(text) > 10_000 {
		return Written{}, fail(CodeInvalidData, data)
	}
	d, err := c.Open(e.Source)
	if err != nil {
		return Written{}, err
	}
	return c.newPDF(e.Target, []string{e.Source, data}, nil, func(out string) error {
		_, err := c.must(data, line([]string{"viewerpref", "set"}, nil, d.link, string(text), out)...)
		return err
	}, func(w *Written) error {
		w.Before = d
		got, err := c.preferences(w.Doc, false)
		if err != nil {
			return err
		}
		names := []string{}
		for name := range got {
			names = append(names, strings.ToLower(name))
		}
		for name := range want {
			if !slices.Contains(names, strings.ToLower(name)) {
				return fail(CodeInvalidData, name)
			}
		}
		w.Facts["preference_count"] = len(got)
		return samePages(w)
	})
}

// ResetPreferences drops every viewer preference.
func (c *Client) ResetPreferences(e Edit) (Written, error) {
	return c.edit(e.Target, e.Source, nil, func(d Doc, out string) ([]string, error) {
		return line([]string{"viewerpref", "reset"}, nil, d.link, out), nil
	}, func(w *Written) error {
		got, err := c.preferences(w.Doc, false)
		if err != nil {
			return err
		}
		if len(got) != 0 {
			return broken("preferences of the new PDF")
		}
		w.Facts["preference_count"] = 0
		return samePages(w)
	})
}
