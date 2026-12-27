package client

import (
	"bytes"
	"context"
	"html"
	"regexp"
	"strings"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

// Marp serializes Markdown images, reference links, background directives
// and styles into the bare template. Code examples remain escaped text.
var (
	frontMatter = regexp.MustCompile(`(?s)^(?:\x{FEFF})?---\r?\n(.*?)\r?\n---(?:\r?\n|$)`)
	themePath   = regexp.MustCompile(`(?im)^\s*theme\s*:\s*["']?(?:[^\r\n]*[/\\]|[^\r\n]*\.css\b|https?:)`)
	styles      = regexp.MustCompile(`(?is)<style\b[^>]*>(.*?)</style>`)
	tags        = regexp.MustCompile(`(?is)<([a-z][a-z0-9:-]*)\b(?:[^"'>]|"[^"]*"|'[^']*')*>`)
	attrs       = regexp.MustCompile(`(?is)\s([a-z:-]+)\s*=\s*("[^"]*"|'[^']*'|[^\s>]+)`)
	cssResource = regexp.MustCompile(`(?is)/\*.*?\*/|"(?:\\.|[^"\\])*"|'(?:\\.|[^'\\])*'|@import\b|image-set\s*\(|\\[a-f0-9]|url\s*\(\s*`)
)

func externalCSS(css string) bool {
	for _, loc := range cssResource.FindAllStringIndex(css, -1) {
		switch css[loc[0]] {
		case '/', '"', '\'':
			continue // CSS comments and quoted content are not resource references.
		case 'u', 'U':
			if embedded(strings.TrimLeft(css[loc[1]:], `"'`)) {
				continue
			}
		}

		return true
	}
	return false
}

func embedded(value string) bool {
	value = strings.TrimSpace(value)
	return strings.HasPrefix(value, "#") || strings.HasPrefix(strings.ToLower(value), "data:")
}

func externalResource(doc []byte) bool {
	for _, style := range styles.FindAllSubmatch(doc, -1) {
		if externalCSS(string(style[1])) {
			return true
		}
	}
	for _, tag := range tags.FindAllSubmatch(doc, -1) {
		for _, attr := range attrs.FindAllSubmatch(tag[0], -1) {
			value := html.UnescapeString(strings.Trim(string(attr[2]), `"'`))
			switch strings.ToLower(string(attr[1])) {
			case "data-background-image":
				if !embedded(value) && !strings.Contains(value, "(") && value != "none" && value != "" {
					return true
				}
			case "style":
				if externalCSS(value) {
					return true
				}
			case "href", "xlink:href":
				if !strings.EqualFold(string(tag[1]), "a") && !embedded(value) {
					return true
				}
			case "srcset":
				return true
			case "src", "poster", "data":
				if !embedded(value) {
					return true
				}
			}
		}
	}
	return false
}

func inspect(ctx context.Context, call provider.Call, program wrap.Program, input string, notes bool) ([]byte, *contract.Outcome, error) {
	var buf bytes.Buffer
	program.Stdout = &buf
	program.Args = []string{"--no-stdin", "--no-config-file", input, "-o", "-", "--template", "bare"}
	ended, problem := wrap.Exec(ctx, call, program)
	if problem != nil || ended.Exit != 0 || !bytes.HasPrefix(buf.Bytes(), []byte("<!DOCTYPE html>")) {
		return nil, problem, errFormat
	}
	doc := buf.Bytes()
	if call.Path == "marpcli theme" || call.Path == "marpcli html" {
		doc = localFonts(doc)
	}
	if externalResource(doc) {
		return nil, nil, ErrInvalid
	}
	if !notes {
		return nil, nil, nil
	}
	buf.Reset()
	program.Args = []string{"--no-stdin", "--no-config-file", input, "-o", "-", "--notes"}
	ended, problem = wrap.Exec(ctx, call, program)
	if problem != nil || ended.Exit != 0 {
		return nil, problem, errFormat
	}
	if buf.Len() == 0 {
		return nil, nil, ErrNoNotes
	}
	return buf.Bytes(), nil, nil
}

// Gaia in Marp 4.5.1 imports web fonts. Keep its local font fallback list
// and remove only the generated import, leaving slide text unchanged.
const gaiaFonts = `@import "https://fonts.bunny.net/css?family=Lato:400,900|Roboto+Mono:400,700&display=swap";`

func localFonts(doc []byte) []byte {
	return styles.ReplaceAllFunc(doc, func(style []byte) []byte {
		return bytes.ReplaceAll(style, []byte(gaiaFonts), nil)
	})
}
