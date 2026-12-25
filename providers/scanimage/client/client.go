// Package client runs scanimage through sdk/wrap, and types its scanners, options, and images.
package client

import (
	"context"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

// Client holds the manifest that declares scanimage.
type Client struct{ Manifest []byte }

// Target is the scanner of a call, with the settings and the time limit of each run.
type Target struct {
	Device   string
	Settings []Setting
	Timeout  time.Duration
}

// Device is one scanner that SANE found.
type Device struct{ Name, Vendor, Model, Type string }

// session is a private folder of settings, which keeps scanimage away from the network.
type session struct {
	c       Client
	call    provider.Call
	dir     string
	timeout time.Duration
	skipped []string
}

func (c Client) program(args []string, dir string, timeout time.Duration) wrap.Program {
	return wrap.Program{
		Name: "scanimage", Args: args, Manifest: c.Manifest, Timeout: timeout,
		// SANE_DEFAULT_DEVICE adds the line listEnd to the list, which proves that the list is whole.
		Env: map[string]string{"LC_ALL": "C", "SANE_CONFIG_DIR": dir, "SANE_DEFAULT_DEVICE": "none"},
	}
}

func (c Client) open(ctx context.Context, call provider.Call, backends []string, timeout time.Duration) (*session, error) {
	if _, problem := wrap.Check(ctx, call, c.program(nil, "", timeout)); problem != nil {
		return nil, &WrapError{*problem}
	}
	dir, err := os.MkdirTemp("", "ncly-scanimage-")
	if err != nil {
		return nil, err
	}
	s := &session{c: c, call: call, dir: dir, timeout: timeout}
	if s.skipped, err = localConfig(dir, backends); err != nil {
		s.close()
		return nil, err
	}
	return s, nil
}

func (s *session) close() { _ = os.RemoveAll(s.dir) }

// start runs scanimage and returns its end, whatever its exit code.
func (s *session) start(ctx context.Context, args ...string) (wrap.Ended, error) {
	ended, problem := wrap.Exec(ctx, s.call, s.c.program(args, s.dir, s.timeout))
	if problem != nil {
		return wrap.Ended{}, &WrapError{*problem}
	}
	return ended, nil
}

func (s *session) run(ctx context.Context, device string, args ...string) (wrap.Ended, error) {
	ended, err := s.start(ctx, args...)
	if err == nil && ended.Exit != 0 {
		err = mapStderr(ended.Stderr, device)
	}
	return ended, err
}

const (
	fieldEnd  = "\x1f"
	recordEnd = "\x1e"
	listEnd   = "default device is `none'\n"
)

// Devices lists the scanners of this machine, and the backends that it did not ask.
func (c Client) Devices(ctx context.Context, call provider.Call, backends []string, timeout time.Duration) ([]Device, []string, error) {
	for _, name := range backends {
		if !slices.Contains(localBackends, name) {
			return nil, nil, invalid("backend", name)
		}
	}
	s, err := c.open(ctx, call, backends, timeout)
	if err != nil {
		return nil, nil, err
	}
	defer s.close()
	ended, err := s.run(ctx, "", "-f", strings.Join([]string{"%d", "%v", "%m", "%t"}, fieldEnd)+recordEnd)
	if err != nil {
		return nil, nil, err
	}
	list, complete := strings.CutSuffix(strings.ToValidUTF8(string(ended.Stdout), "\uFFFD"), listEnd)
	devices := []Device{}
	for list != "" && complete {
		var record string
		record, list, complete = strings.Cut(list, recordEnd)
		fields := strings.Split(record, fieldEnd)
		if len(fields) != 4 || fields[0] == "" {
			complete = false
			break
		}
		devices = append(devices, Device{fields[0], fields[1], fields[2], fields[3]})
	}
	if !complete {
		return nil, nil, runtimeError("unknown list of scanners")
	}
	return devices, s.skipped, nil
}

func (t Target) check() error {
	switch {
	case strings.TrimSpace(t.Device) == "", strings.ContainsRune(t.Device, 0), t.Device[0] == ':', strings.HasPrefix(t.Device, "fakeusb"):
		return invalid("device", t.Device)
	case networkDevice(t.Device):
		return invalid("network", t.Device)
	}
	return nil
}

// connect opens a session and checks the settings against the options of the scanner.
func (c Client) connect(ctx context.Context, call provider.Call, t Target) (*session, []Option, error) {
	if err := t.check(); err != nil {
		return nil, nil, err
	}
	s, err := c.open(ctx, call, nil, t.Timeout)
	if err != nil {
		return nil, nil, err
	}
	options, _, err := s.options(ctx, Target{Device: t.Device})
	if err == nil {
		err = known(t.Settings, options)
	}
	if err != nil {
		s.close()
		return nil, nil, err
	}
	return s, options, nil
}

func (s *session) options(ctx context.Context, t Target) ([]Option, []Adjustment, error) {
	ended, err := s.run(ctx, t.Device, append(t.args(), "--format=pnm", "-A")...)
	if err != nil {
		return nil, nil, err
	}
	adjusted, err := adjustments(ended.Stderr, t.Settings)
	if err != nil {
		return nil, nil, err
	}
	options, err := parseOptions(ended.Stdout)
	return options, adjusted, err
}

// Options lists the options of a scanner as they stand after the settings of t.
func (c Client) Options(ctx context.Context, call provider.Call, t Target) ([]Option, []Adjustment, error) {
	s, options, err := c.connect(ctx, call, t)
	if err != nil {
		return nil, nil, err
	}
	defer s.close()
	if len(t.Settings) == 0 {
		return options, []Adjustment{}, nil
	}
	return s.options(ctx, t)
}

// Check sets the options without a scan, and returns the values that the scanner changed.
func (c Client) Check(ctx context.Context, call provider.Call, t Target) ([]Adjustment, error) {
	s, _, err := c.connect(ctx, call, t)
	if err != nil {
		return nil, err
	}
	defer s.close()
	return s.check(ctx, t)
}

func (s *session) check(ctx context.Context, t Target) ([]Adjustment, error) {
	ended, err := s.run(ctx, t.Device, append(t.args(), "--format=pnm", "-n")...)
	if err != nil {
		return nil, err
	}
	return adjustments(ended.Stderr, t.Settings)
}
