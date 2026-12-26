// Package client runs gdal through sdk/wrap on private outputs, and reads each result back before its publication.
package client

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

const program = "gdal"

// answerLimit bounds a JSON answer of gdal that the client keeps in memory.
const answerLimit = 64_000_000

// Client holds the manifest that declares gdal.
type Client struct{ Manifest []byte }

// Request describes one call. Confirm asks before it replaces a file, and is nil without a terminal.
type Request struct {
	Verb          string
	Args          []string
	Flags         map[string]string
	Lists         map[string][]string
	DryRun, Force bool
	Confirm       func(path string) error
	declared      func(verb string) map[string]contract.Flag
}

func (r Request) on(name string) bool { return r.Flags[name] == "true" }

// declare gives the flags of each command, as the manifest names them. The first question reads the manifest, which takes a tenth of a second.
func (c Client) declare() func(verb string) map[string]contract.Flag {
	read := sync.OnceValues(func() (contract.Manifest, error) { return contract.ParseManifest(c.Manifest, "") })
	return func(verb string) map[string]contract.Flag {
		m, err := read()
		cmd, ok := m.Command("gdal " + verb)
		if err != nil || !ok || len(cmd.Args) == 0 {
			// A name such as "raster overview" only groups commands.
			return nil
		}
		list := map[string]contract.Flag{}
		for _, f := range cmd.Flags {
			list[f.Name] = f
		}
		return list
	}
}

// Facts holds the answer keys of one result.
type Facts = map[string]any

// session is one private folder and the calls that use it.
type session struct {
	ctx      context.Context
	call     provider.Call
	manifest []byte
	dir      string
	messages []string
}

// open checks gdal, then makes the private folder. The caller runs the returned function at the end.
func (c Client) open(ctx context.Context, call provider.Call) (*session, func(), error) {
	s := &session{ctx: ctx, call: call, manifest: c.Manifest, messages: []string{}}
	if _, problem := wrap.Check(ctx, call, s.program(nil)); problem != nil {
		return nil, nil, &WrapError{*problem}
	}
	dir, err := os.MkdirTemp("", "ncly-gdal-")
	if err != nil {
		return nil, nil, err
	}
	if dir, err = filepath.Abs(dir); err != nil {
		return nil, nil, err
	}
	s.dir = dir
	return s, func() { _ = os.RemoveAll(dir) }, nil
}

// remote names the drivers that contact a server or start another program. GDALG runs the pipeline that its file holds, and a step there can be a command. A local file can select one of them by its content.
const remote = "WMS,WMTS,WCS,WFS,OAPIF,CSW,HTTP,OGCAPI,STACTA,STACIT,PLMOSAIC,PLSCENES,EEDA,EEDAI,DAAS,NGW,Carto,AmigoCloud," +
	"Elasticsearch,MSSQLSpatial,PostgreSQL,PostGISRaster,MySQL,ODBC,PGeo,ADBC,GPSBabel,GMLAS,GDALG"

// program keeps gdal local: no server and no grid download.
// It also stops a sidecar beside an input, the code of a VRT, and the options of the user's files.
func (s *session) program(args []string) wrap.Program {
	return wrap.Program{Name: program, Args: args, Manifest: s.manifest, OutputLimit: answerLimit, Env: map[string]string{
		"GDAL_SKIP": remote, "GDAL_HTTP_PROXY": "127.0.0.1:9", "GDAL_HTTPS_PROXY": "127.0.0.1:9", "GDAL_HTTP_MAX_RETRY": "0", "PROJ_NETWORK": "OFF",
		"GDAL_PAM_ENABLED": "NO", "GDAL_VRT_ENABLE_PYTHON": "NO", "OGR_SQLITE_LOAD_EXTENSIONS": "", "GDAL_CONFIG_FILE": os.DevNull, "CPL_DEBUG": "OFF", "CPL_LOG": "",
	}}
}

func (s *session) exec(p wrap.Program) (wrap.Ended, error) {
	ended, problem := wrap.Exec(s.ctx, s.call, p)
	if problem != nil {
		return ended, &WrapError{*problem}
	}
	return ended, nil
}

// gdal runs one command and gives its stdout. It refuses each exit but 0, and an error on stderr with the exit 0.
func (s *session) gdal(args ...string) ([]byte, error) {
	ended, err := s.exec(s.program(args))
	if err != nil {
		return nil, err
	}
	rep := read(ended.Stderr)
	if ended.Exit != 0 || len(rep.errors) > 0 {
		return nil, s.failed(ended.Exit, ended.Stderr)
	}
	s.note(rep)
	return ended.Stdout, nil
}

// stream runs one command whose stdout can be large, and gives it to decode.
func (s *session) stream(decode func(io.Reader) error, args ...string) error {
	path := filepath.Join(s.dir, "answer.json")
	defer func() { _ = os.Remove(path) }()
	ended, problem, err := wrap.StreamFile(s.ctx, s.call, s.program(args), path)
	switch {
	case problem != nil:
		return &WrapError{*problem}
	case err != nil:
		return err
	}
	if rep := read(ended.Stderr); ended.Exit != 0 || len(rep.errors) > 0 {
		return s.failed(ended.Exit, ended.Stderr)
	}
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	return decode(f)
}

func (s *session) note(rep report) {
	for _, text := range rep.warnings {
		s.messages = append(s.messages, s.show(text))
	}
}

// tell adds a message of the client to those of gdal.
func (s *session) tell(id string, data map[string]any) {
	s.messages = append(s.messages, s.call.Printer.T("gdal.text."+id, data))
}

// show removes the private folder from a text of gdal.
func (s *session) show(text string) string { return strings.ReplaceAll(text, s.dir+"/", "") }

// drift reports an answer of gdal that the client cannot read.
func drift(what string) error { return errors.New("gdal gave an unknown answer: " + what) }
