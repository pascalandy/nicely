package client

import (
	"bytes"
	"encoding/base64"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"golang.org/x/net/html"
)

// Contents counts what an output page holds, also inside its frames and its stylesheets.
type Contents struct {
	Images, Styles, Scripts, Fonts, Frames, Audio, Videos int
	// Remote counts the assets that stay on the web. Left counts those that monolith never embeds, such as an object.
	Remote, Left int
	// LocalLinks counts the links to files of this computer, and Replaced the characters that monolith could not read.
	LocalLinks, Replaced int
	// UnwrappedNoscripts counts top-level noscript elements unwrapped into comment-delimited markup.
	UnwrappedNoscripts int

	firstLeft, policy, baseHref string
	topNoscripts                int
	closed, dropsRule           bool
	missing                     map[string]bool
	// suspects holds the scripts that would break the page, and broken the one that does.
	suspects map[string]string
	charsets []string
	broken   string
	other    int
}

// emptyImage starts the image that takes the place of a removed one.
const emptyImage = "data:image/png,%89PNG%0D%0A%1A%0A%00%00%00%0DIHDR%00%00%00%0D%00%00%00%0D"

var scheme = regexp.MustCompile(`^[a-z][a-z0-9+.-]*:`)

// refer counts one address of an asset, and reports whether it holds data.
func (c *Contents) refer(kind *int, address string) bool {
	address = strings.TrimSpace(address)
	start := strings.ToLower(address[:min(len(address), 40)])
	switch {
	case address == "", address[0] == '#', strings.HasPrefix(address, emptyImage):
	case strings.HasPrefix(start, "data:"):
		*kind++
		return true
	case strings.HasPrefix(start, "http:"), strings.HasPrefix(start, "https:"), strings.HasPrefix(start, "//"):
		c.Remote++
	case scheme.MatchString(start) && !strings.HasPrefix(start, "file:"), c.missing[withoutFragment(address)]:
	default:
		c.Left++
		if c.firstLeft == "" {
			c.firstLeft = address
		}
	}
	return false
}

// link counts a link that only works on this computer.
func (c *Contents) link(address string) {
	if strings.HasPrefix(strings.ToLower(strings.TrimSpace(address)), "file:") {
		c.LocalLinks++
	}
}

// data decodes a data URL of the given type.
func data(address, kind string) ([]byte, bool) {
	head, body, found := strings.Cut(withoutFragment(strings.TrimSpace(address)), ",")
	if !found || !strings.HasPrefix(strings.ToLower(head), "data:"+kind) {
		return nil, false
	}
	if strings.HasSuffix(head, ";base64") {
		raw, err := base64.StdEncoding.DecodeString(body)
		return raw, err == nil
	}
	text, err := url.PathUnescape(body)
	return []byte(text), err == nil
}

func (c *Contents) replaced(raw []byte) {
	c.Replaced += bytes.Count(raw, []byte("\uFFFD")) + bytes.Count(raw, []byte("&#65533;"))
}

// page reads the output page, and markup reads any HTML inside it.
func (c *Contents) page(raw []byte, missing map[string]bool) {
	c.missing = missing
	c.replaced(raw)
	c.closed = c.markup(raw, true)
}

// markup reports whether the text ends with its html element, and then only with comments.
func (c *Contents) markup(raw []byte, top bool) bool {
	c.findBroken(raw)
	z := html.NewTokenizer(bytes.NewReader(raw))
	var inside, media string
	closed := false
	openUnwrapped := 0
	for {
		kind := z.Next()
		switch kind {
		case html.ErrorToken:
			return closed
		case html.CommentToken:
			comment := z.Raw()
			closed = closed && bytes.HasSuffix(comment, []byte("-->"))
			if top {
				switch {
				case bytes.Equal(comment, []byte("<!--noscript-->")):
					openUnwrapped++
				case bytes.Equal(comment, []byte("<!--/noscript-->")) && openUnwrapped > 0:
					openUnwrapped--
					c.UnwrappedNoscripts++
				}
			}
		case html.TextToken:
			text := z.Raw()
			if len(bytes.TrimSpace(text)) == 0 {
				continue
			}
			closed = false
			switch inside {
			case "script":
				c.Scripts++
			case "style":
				c.Styles++
				c.css(string(text))
			case "noscript":
				c.markup(text, false)
			}
		case html.EndTagToken:
			name, _ := z.TagName()
			closed, inside = string(name) == "html", ""
			if string(name) == media {
				media = ""
			}
		case html.StartTagToken, html.SelfClosingTagToken:
			tag := z.Token()
			closed, inside = false, tag.Data
			if tag.Data == "audio" || tag.Data == "video" {
				media = tag.Data
			}
			attributes := map[string]string{}
			for _, a := range tag.Attr {
				if _, repeated := attributes[a.Key]; !repeated {
					attributes[a.Key] = a.Val
				}
			}
			if top && tag.Data == "noscript" {
				c.topNoscripts++
			}
			if top && c.baseHref == "" && tag.Data == "base" {
				c.baseHref = attributes["href"]
			}
			if top && c.policy == "" && tag.Data == "meta" && strings.EqualFold(attributes["http-equiv"], "Content-Security-Policy") {
				c.policy = attributes["content"]
			}
			c.element(tag.Data, media, attributes)
		}
	}
}

func (c *Contents) element(name, media string, a map[string]string) {
	if a["style"] != "" {
		c.css(a["style"])
	}
	switch name {
	case "link":
		rel := strings.Fields(strings.ToLower(a["rel"]))
		switch {
		case slices.Contains(rel, "icon"), slices.Contains(rel, "apple-touch-icon"):
			c.refer(&c.Images, a["href"])
		case slices.Contains(rel, "stylesheet"):
			c.sheet(a["href"])
		default:
			c.link(a["href"])
		}
	case "a", "area":
		c.link(a["href"])
	case "form":
		c.link(a["action"])
	case "script":
		c.refer(&c.Scripts, a["src"])
	case "img":
		c.refer(&c.Images, a["src"])
		c.set(a["srcset"])
	case "input":
		if strings.EqualFold(a["type"], "image") {
			c.refer(&c.Images, a["src"])
		}
	case "body":
		c.refer(&c.Images, a["background"])
	case "image", "use":
		c.refer(&c.Images, a["href"])
		c.refer(&c.Images, a["xlink:href"])
	case "audio":
		c.refer(&c.Audio, a["src"])
	case "video":
		c.refer(&c.Videos, a["src"])
		c.refer(&c.Images, a["poster"])
	case "source":
		if media == "audio" {
			c.refer(&c.Audio, a["src"])
		} else {
			c.refer(&c.Videos, a["src"])
		}
		c.set(a["srcset"])
	case "track", "embed":
		c.refer(&c.other, a["src"])
	case "object":
		c.refer(&c.other, a["data"])
	case "iframe", "frame":
		c.frame(a["src"], a["srcdoc"])
	}
}

func (c *Contents) frame(address, inline string) {
	if inline != "" {
		c.Frames++
		c.markup([]byte(inline), false)
		return
	}
	if !c.refer(&c.Frames, address) {
		return
	}
	if raw, ok := data(address, "text/html"); ok {
		c.replaced(raw)
		c.markup(raw, false)
	}
}

func (c *Contents) sheet(address string) {
	if !c.refer(&c.Styles, address) {
		return
	}
	if raw, ok := data(address, "text/css"); ok {
		c.replaced(raw)
		c.css(string(raw))
	}
}

// set reads the addresses of a srcset. Each one starts the text, or follows a comma and a space.
func (c *Contents) set(text string) {
	first := true
	for _, word := range strings.Fields(text) {
		if first {
			c.refer(&c.Images, strings.TrimSuffix(word, ","))
		}
		first = strings.HasSuffix(word, ",")
	}
}
