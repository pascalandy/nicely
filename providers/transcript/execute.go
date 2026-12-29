package transcript

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/record"
)

// maxCandidates bounds the result folders that one intent tries: name,
// then name-2 up to name-1000.
const maxCandidates = 1000

var newRunID = record.NewID

// execute runs the prepared job under the run ID of the call, or a new one,
// as Records and replay in spec/records-and-replay.md defines. It takes the
// run lock first for a caller-named run, then replays completion or refuses
// uncertainty. An unnamed run checks its output and key before opening.
// A new attempt starts with the resolved job and granted key.
func execute(ctx context.Context, call provider.Call, j job, id string) contract.Outcome {
	p := call.Printer
	runs, problem := record.Runs(p)
	if problem != nil {
		return refused(problem)
	}
	generated := id == ""
	var key string
	if generated {
		key, problem = prepareAttempt(ctx, call, &j)
		if problem != nil {
			return refusal(problem, "")
		}
		id = newRunID(time.Now())
	}
	run, err := runs.Open(ctx, id)
	var bad *record.UnreadableError
	switch {
	case errors.Is(err, record.ErrBusy):
		return refusal(inspect(p, contract.Temporary, id, "transcript.run.busy", map[string]any{"ID": id}), id)
	case errors.As(err, &bad):
		return refusal(unreadable(p, bad.File, id), id)
	case ctx.Err() != nil:
		return failed(stopCause(ctx, p, j), "")
	case err != nil:
		return refusal(unsaved(p, runs.Dir), id)
	}
	defer run.Close()
	if run.Record != nil {
		completed, problem := decide(p, call, j, run.Record, run.File(), id)
		if problem != nil {
			return refusal(problem, id)
		}
		if completed {
			return replay(call, run.Record, run.File(), id)
		}
		if problem := restore(p, run.Record, run.File(), id, &j); problem != nil {
			return refusal(problem, id)
		}
	}
	if !generated || run.Record != nil {
		key, problem = prepareAttempt(ctx, call, &j)
		if problem != nil {
			return refusal(problem, savedID(run))
		}
	}
	a := &attempt{call: call, p: p, j: j, run: run, saved: run.Record != nil}
	return a.execute(ctx, key)
}

// prepareAttempt checks the output and key before a new attempt can start.
func prepareAttempt(ctx context.Context, call provider.Call, j *job) (string, *contract.Problem) {
	if problem := resolve(ctx, call, j); problem != nil {
		return "", problem
	}
	key, problem := call.Key("deepgram")
	if problem == nil && !headerSafe(key) {
		problem = keyUnusable(call.Printer)
	}
	return key, problem
}

// headerSafe reports whether a key holds only visible ASCII. Only such a
// key goes into the header of a request as it is, so no error of that
// request can quote it.
func headerSafe(key string) bool {
	for _, r := range key {
		if r < '!' || r > '~' {
			return false
		}
	}
	return key != ""
}

// keyUnusable is the AUTH_REJECTED of a key that no request can carry. It
// never quotes the key, and a human replaces it as after a refusal.
func keyUnusable(p *i18n.Printer) *contract.Problem {
	login := []string{"ncly", "auth", "login", "deepgram"}
	return &contract.Problem{Code: contract.AuthRejected, Message: p.T("transcript.run.key_unusable"), Hint: strings.Join(login, " "), Next: login}
}

// attempt is one attempt of a run through the protocol of spec/protocol.md.
// Its record exists once the plan is valid. Its step turns unknown once the
// record holds the intent, and its result folder exists once reserved.
type attempt struct {
	call  provider.Call
	p     *i18n.Printer
	j     job
	run   *record.Run
	s     *session
	saved bool
	begun bool
	dir   string
	// codes holds the program warnings of the terminal step.
	codes []string
}

func (a *attempt) execute(ctx context.Context, key string) contract.Outcome {
	s, problem := start(ctx, a.call, a.j, false, map[string]string{"DEEPGRAM_API_KEY": key})
	if problem != nil {
		return a.refuse(problem)
	}
	a.s = s
	defer s.close()
	if problem := s.plan(ctx, a.p, a.j); problem != nil || ctx.Err() != nil {
		return a.refuse(problem)
	}
	if err := a.create(); err != nil {
		return a.refuse(unsaved(a.p, filepath.Dir(a.run.File())))
	}
	m, problem := a.next(ctx)
	switch {
	case ctx.Err() != nil:
		return a.stop(ctx)
	case problem != nil:
		return a.end(record.StepPending, problem)
	case m.Type == "step":
		return a.terminal(ctx, m)
	case m.Type != "intent":
		return a.end(record.StepPending, s.broke(a.p, "transcript.protocol.order"))
	case !validName(m.Name) || m.Tools["transcript"] == "" || m.Tools["yt-dlp"] == "":
		return a.end(record.StepPending, s.broke(a.p, "transcript.protocol.intent"))
	}
	a.run.Record.Tools = map[string]string{"transcript": m.Tools["transcript"], "yt-dlp": m.Tools["yt-dlp"]}
	if problem := a.reserve(m.Name); problem != nil {
		return a.end(record.StepFailed, problem)
	}
	s.send(ack{ProtocolVersion: protocolVersion, Type: "ack", Item: a.j.url, Step: stepID, OutputDir: a.dir})
	// The runner still stops the engine on cancellation and closes its output.
	// Read a final step already in flight before deciding what survived.
	m, problem = a.next(context.WithoutCancel(ctx))
	switch {
	case ctx.Err() != nil && (problem != nil || m.Type != "step"):
		return a.stop(ctx)
	case problem != nil:
		return a.end(record.StepUnknown, problem)
	case m.Type != "step":
		return a.end(record.StepUnknown, s.broke(a.p, "transcript.protocol.order"))
	}
	return a.terminal(ctx, m)
}

// create durably records the validated plan with its pending step. A new
// record holds the values that this preparation selected. A new attempt of a
// pending run keeps the values of its record.
func (a *attempt) create() error {
	if a.saved {
		return a.run.Again(nclyVersion(), map[string]string{})
	}
	return a.run.Create(record.Record{
		Path:        a.call.Path,
		NclyVersion: nclyVersion(),
		Inputs:      inputs(a.j),
		Resolved:    resolved(a.j),
		Tools:       map[string]string{},
		Items:       []record.Item{{Key: a.j.url, Steps: []record.Step{{ID: stepID, Effect: record.EffectPaid}}}},
	})
}

// next reads the next message for the item, and the problem of an engine
// that broke the protocol before it.
func (a *attempt) next(ctx context.Context) (message, *contract.Problem) {
	m, open, broken := a.s.next(ctx)
	switch {
	case ctx.Err() != nil:
		return m, nil
	case broken:
		return m, a.s.broke(a.p, "transcript.protocol.malformed")
	case !open:
		if result := a.s.wait(); result.Exit != 0 {
			return m, a.s.broke(a.p, "transcript.protocol.exit")
		}
		return m, a.s.broke(a.p, "transcript.protocol.step")
	case m.ProtocolVersion != protocolVersion:
		return m, a.s.broke(a.p, "transcript.protocol.version")
	case m.Item != a.j.url || m.Step != stepID:
		return m, a.s.broke(a.p, "transcript.protocol.item")
	}
	return m, nil
}

// validName reports whether the engine's proposed name is one folder name.
func validName(name string) bool {
	return name != "" && name != "." && name != ".." && filepath.Base(name) == name && len(name) <= 200
}

// reserve records each candidate result folder before it creates it with
// an exclusive mkdir, as Output and cookies in spec/output-and-cookies.md
// asks. The candidates are name, then name-2, name-3, and so on. Begin records the candidate
// and the unknown step. The parent is synced, so the folder survives a
// crash before the ack. The ack has not left, so a failure here sends no
// audio, and the step fails.
func (a *attempt) reserve(name string) *contract.Problem {
	for n := 1; n <= maxCandidates; n++ {
		dir := filepath.Join(a.j.output, name)
		if n > 1 {
			dir += "-" + strconv.Itoa(n)
		}
		a.run.Record.Items[0].OutputDir = &dir
		if err := a.run.Begin(0, 0); err != nil {
			return unsaved(a.p, filepath.Dir(a.run.File()))
		}
		a.begun = true
		err := os.Mkdir(dir, 0o755)
		if errors.Is(err, fs.ErrExist) {
			continue
		}
		if err == nil {
			err = syncPath(a.j.output)
		}
		if err != nil {
			break
		}
		a.dir = dir
		return nil
	}
	data := map[string]any{"Dir": a.j.output}
	return &contract.Problem{Code: contract.Runtime, Message: a.p.T("transcript.run.reserve_failed", data), Hint: a.p.T("transcript.run.reserve_failed_hint", data)}
}
