// Package client runs zbarimg behind typed requests, results, and errors.
package client

import (
	"bytes"
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

// Symbologies lists the code types that the manual lets a caller enable alone.
var Symbologies = []string{"codabar", "code128", "code39", "code93", "ean13", "ean8", "i25", "qrcode"}

var typeNames = map[string]string{
	"Codabar": "codabar", "CODE-128": "code128", "CODE-39": "code39", "CODE-93": "code93",
	"EAN-13": "ean13", "EAN-8": "ean8", "I2/5": "i25", "QR-Code": "qrcode",
}

func symbologyName(kind string) string {
	if name, ok := typeNames[kind]; ok {
		return name
	}
	return strings.ToLower(kind)
}

const outputLimit = 32_000_000

// Client runs zbarimg through sdk/wrap.
type Client struct{ Manifest []byte }

// Request selects the image and how zbarimg reads it.
type Request struct {
	Input       string
	Symbologies []string
	Inverted    bool
	First       bool
}

func (r Request) options() []string {
	args := []string{"--nodbus"}
	if len(r.Symbologies) > 0 {
		args = append(args, "-Sdisable")
		for _, name := range r.Symbologies {
			args = append(args, "-S"+name+".enable")
		}
	}
	if r.Inverted {
		args = append(args, "-Stest-inverted")
	}
	if r.First {
		args = append(args, "--oneshot")
	}
	return args
}

func (r Request) check() error {
	for _, name := range r.Symbologies {
		if !slices.Contains(Symbologies, name) {
			return &UsageError{Field: "symbology", Detail: "unknown symbology " + provider.Display(name)}
		}
	}
	return nil
}

func (c Client) program(input string, args []string) wrap.Program {
	return wrap.Program{
		Name: "zbarimg", Args: args, Env: map[string]string{"LC_ALL": "C"},
		OutputLimit: outputLimit, Manifest: c.Manifest, Input: input,
	}
}

func (c Client) prerequisite(ctx context.Context, call provider.Call) error {
	if _, problem := wrap.Check(ctx, call, c.program("", nil)); problem != nil {
		return &WrapOutcomeError{Outcome: *problem}
	}
	return nil
}

func (c Client) exec(ctx context.Context, call provider.Call, input string, args []string) (wrap.Ended, error) {
	ended, problem := wrap.Exec(ctx, call, c.program(input, args))
	if problem != nil {
		return wrap.Ended{}, &WrapOutcomeError{Outcome: *problem}
	}
	return ended, nil
}

// Scan returns each code of one image. An image without a code gives an empty list.
func (c Client) Scan(ctx context.Context, call provider.Call, req Request) ([]Code, error) {
	if err := c.prerequisite(ctx, call); err != nil {
		return nil, err
	}
	if err := req.check(); err != nil {
		return nil, err
	}
	codes, err := c.read(ctx, call, req, false)
	return codes, err
}

// read returns the codes of an image. When exact is set, or zbarimg guessed the charset of the
// only code, a second pass replaces the payload with its exact bytes.
func (c Client) read(ctx context.Context, call provider.Call, req Request, exact bool) ([]Code, error) {
	format, err := imageFormat(req.Input)
	if err != nil {
		return nil, err
	}
	if err := checkContainer(req.Input, format); err != nil {
		return nil, err
	}
	link, remove, err := alias(req.Input)
	if err != nil {
		return nil, err
	}
	defer remove()
	operand := format + ":" + link
	codes, err := c.list(ctx, call, req, operand)
	if err != nil {
		return nil, err
	}
	if len(codes) != 1 || !exact && !codes[0].Guessed {
		return codes, nil
	}
	if req.First {
		// The binary mode ignores --oneshot and joins the payloads of all codes, so count them.
		req.First = false
		all, err := c.list(ctx, call, req, operand)
		if err != nil {
			return nil, err
		}
		if len(all) > 1 {
			if exact && codes[0].Guessed {
				return nil, &MultipleCodesError{Path: req.Input, Count: len(all)}
			}
			// zbarimg prints an ASCII payload unchanged, so it is exact already.
			return codes, nil
		}
	}
	if err := c.readExact(ctx, call, req, operand, &codes[0]); err != nil {
		return nil, err
	}
	return codes, nil
}

func (c Client) list(ctx context.Context, call provider.Call, req Request, operand string) ([]Code, error) {
	ended, err := c.exec(ctx, call, req.Input, append(req.options(), "--xml", operand))
	if err != nil {
		return nil, err
	}
	if ended.Exit != 0 && ended.Exit != 4 {
		return nil, mapStderr(req.Input, ended.Exit, ended.Stderr)
	}
	codes, err := parseCodes(bytes.ReplaceAll(ended.Stdout, []byte("href='"+operand+"'"), nil))
	if err != nil {
		return nil, &RuntimeError{Err: err}
	}
	if (ended.Exit == 0) != (len(codes) > 0) {
		return nil, &RuntimeError{Err: fmt.Errorf("exit %d with %d codes", ended.Exit, len(codes))}
	}
	return codes, nil
}

func (c Client) readExact(ctx context.Context, call provider.Call, req Request, operand string, code *Code) error {
	ended, err := c.exec(ctx, call, req.Input, append(req.options(), "--quiet", "--raw", "-Sbinary", operand))
	if err != nil {
		return err
	}
	if ended.Exit != 0 {
		return mapStderr(req.Input, ended.Exit, ended.Stderr)
	}
	if len(ended.Stdout) == 0 || !code.Guessed && !bytes.Equal(ended.Stdout, code.Payload) {
		return &RuntimeError{Err: fmt.Errorf("the two reads of the payload differ")}
	}
	code.Payload, code.Guessed = ended.Stdout, false
	return nil
}
