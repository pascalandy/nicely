package client

import "strings"

// checkCSS refuses a style that names a file or an address, before Inkscape can read it.
// It reads comments, strings and url() one by one, so that none of them can hide a rule.
func checkCSS(text string) error {
	s := strings.ToLower(text)
	for len(s) > 0 {
		switch {
		case strings.HasPrefix(s, "/*"):
			end := strings.Index(s[2:], "*/")
			if end < 0 {
				return refuse(Broken)
			}
			s = s[end+4:]
		case s[0] == '"' || s[0] == '\'':
			_, rest, err := quoted(s)
			if err != nil {
				return err
			}
			s = rest
		case strings.HasPrefix(s, "url("):
			rest, err := checkURL(s[len("url("):])
			if err != nil {
				return err
			}
			s = rest
		case strings.HasPrefix(s, "@import"):
			return refuse(External)
		case strings.HasPrefix(s, "@font-face"):
			return refuse(Font)
		case s[0] == '\\':
			return refuse(Unsupported)
		default:
			s = s[1:]
		}
	}
	return nil
}

// quoted returns the value of the string that starts s, and the text after it.
func quoted(s string) (string, string, error) {
	end := strings.IndexByte(s[1:], s[0])
	if end < 0 {
		return "", "", refuse(Broken)
	}
	value := s[1 : end+1]
	if strings.ContainsAny(value, "\\\r\n\f") {
		return "", "", refuse(Unsupported)
	}
	return value, s[end+2:], nil
}

// checkURL takes the text after "url(", accepts an object of the drawing or data, and returns the text after ")".
func checkURL(s string) (string, error) {
	s = strings.TrimLeft(s, " \t\r\n\f")
	var value string
	if s != "" && (s[0] == '"' || s[0] == '\'') {
		var err error
		if value, s, err = quoted(s); err != nil {
			return "", err
		}
		s = strings.TrimLeft(s, " \t\r\n\f")
		if !strings.HasPrefix(s, ")") {
			return "", refuse(Broken)
		}
	} else {
		end := strings.IndexByte(s, ')')
		if end < 0 {
			return "", refuse(Broken)
		}
		value, s = s[:end], s[end:]
		if strings.ContainsAny(value, "\\\"'(") {
			return "", refuse(Unsupported)
		}
	}
	value = strings.TrimSpace(value)
	if value != "" && !strings.HasPrefix(value, "#") && !strings.HasPrefix(value, "data:") {
		return "", refuse(External)
	}
	return s[1:], nil
}
