package client

import (
	"context"
	"strconv"
	"strings"

	"github.com/pascalandy/nicely/sdk/provider"
)

// resourceKind names what an object holds, and writes it when out is a path.
func (s session) resourceKind(input string, object int, out ...string) (string, error) {
	var got struct{ Kind string }
	args := append([]string{fileArg(input), strconv.Itoa(object)}, out...)
	if err := decode(input, s.ask("extract.js", input, args...), &got); err != nil {
		return "", err
	}
	if got.Kind == "" {
		return "", &Error{CodeObjectNotFound, strconv.Itoa(object)}
	}
	return got.Kind, nil
}

// ExtractResource writes one image as PNG, or the file of one embedded font.
func (c Client) ExtractResource(ctx context.Context, call provider.Call, input string, to Target, object int) (Written, error) {
	kind := ""
	w, err := c.write(ctx, call, to, job{
		inputs: []string{input}, need: session.readPDF,
		plan: func(s session, docs []Document) (int, error) {
			var err error
			kind, err = s.resourceKind(input, object)
			return docs[0].Pages, err
		},
		make: func(s session, _ []Document, stage string, _ *Written) error {
			_, err := s.resourceKind(input, object, stage)
			return err
		},
		verify: func(data []byte) error {
			if kind == "image" {
				return verifyPNG(data)
			}
			return nil
		},
	})
	w.Kind = kind
	return w, err
}

// ExtractStream writes the decoded bytes of one stream.
func (c Client) ExtractStream(ctx context.Context, call provider.Call, input string, to Target, object string) (Written, error) {
	return c.write(ctx, call, to, job{
		inputs: []string{input}, format: "binary", need: session.readPDF, verify: func([]byte) error { return nil },
		plan: func(s session, docs []Document) (int, error) {
			text, err := s.object(input, object, "-g")
			if err == nil && !strings.HasSuffix(strings.TrimSpace(text), " stream") {
				err = &Error{CodeObjectNotFound, object}
			}
			return docs[0].Pages, err
		},
		make: func(s session, _ []Document, stage string, _ *Written) error {
			_, err := s.run(input, "show", "-b", "-o", stage, fileArg(input), object)
			return err
		},
	})
}

// RunScript runs a script of the user. The script writes its result at scriptArgs[0].
func (c Client) RunScript(ctx context.Context, call provider.Call, script string, to Target, words []string) (Written, error) {
	return c.write(ctx, call, to, job{
		inputs: []string{script}, format: "script", unplanned: true, verify: func([]byte) error { return nil },
		plan: func(session, []Document) (int, error) { return 0, nil },
		make: func(s session, _ []Document, stage string, w *Written) error {
			ended, err := s.exec(script, append([]string{"run", fileArg(script), stage}, words...)...)
			if err != nil {
				return err
			}
			if ended.Exit != 0 {
				return &Error{CodeScriptFailed, script}
			}
			w.Printed = string(ended.Stdout)
			return nil
		},
	})
}
