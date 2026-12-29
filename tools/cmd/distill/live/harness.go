package live

// The isolated harness uses the pinned SDK and emits observations from actual commands.
// It never reads caller credentials or accepts pre-recorded test events.
// Each assertion runs the command of its job in a fresh folder with every fixture.
// The sandbox gives the provider no network and no folder to write but that one.
const harness = harnessMain + harnessHelpers

const harnessMain = `package liveharness
import (
 "bytes"
 "context"
 "crypto/sha256"
 "encoding/hex"
 "encoding/json"
 "errors"
 "fmt"
 "github.com/pascalandy/nicely/sdk/contract"
 "io"
 "io/fs"
 "maps"
 "os"
 "os/exec"
 "path"
 "path/filepath"
 "reflect"
 "slices"
 "strconv"
 "strings"
 "testing"
 "time"
)
func TestDistill(t *testing.T) {
 raw, err := os.ReadFile("input.json"); if err != nil { t.Fatalf("DISTILL_DIAGNOSTIC harness [init]: %v", err) }
 var in input; if err := json.Unmarshal(raw, &in); err != nil { t.Fatalf("DISTILL_DIAGNOSTIC harness [init]: %v", err) }
 manifest,err:=os.ReadFile(in.Executable+".toml"); if err!=nil{t.Fatalf("DISTILL_DIAGNOSTIC harness [init]: %v", err)}
 m,err:=contract.ParseManifest(manifest,in.Tool);if err!=nil{t.Fatalf("DISTILL_DIAGNOSTIC harness [init]: %v", err)}
 validators := map[schemaKey]*contract.Validator{}
 runs := 0
 for _, c := range in.Cases { t.Run(c.ID, func(t *testing.T) {
  if c.Skip { t.Skip("DISTILL_DIAGNOSTIC case [skip]: required case disabled") }
  for _, a := range c.Assertions {
   fail := func(stage, detail string) { t.Fatalf("DISTILL_DIAGNOSTIC %s/%s [%s]: %s", a.Job, a.ID, stage, detail) }
   for p, want := range in.Hashes {
    data, err := os.ReadFile(p)
    info, statErr := os.Lstat(p)
    if err != nil || statErr != nil || !info.Mode().IsRegular() || sum(data) != want { fail("artifacts", "artifact changed") }
   }
   command, ok := declared(m, a.Args)
   if !ok { fail("preflight", "no declared command for the arguments") }
   if want, bound := in.Commands[a.Job]; bound && strings.Join(command.Path, " ") != want { fail("preflight", "assertion must run the command of its job") }
   if command.Effects == nil || command.Effects.Network || command.Effects.Paid || len(command.Requires.Keys) != 0 { fail("preflight", "only local commands are supported") }
   if command.Effects.UserWrites && a.Expected.Exit == 0 && len(a.Expected.Files) == 0 { fail("preflight", "a command that writes needs an expected file") }
   dryRun := isDryRun(command, a.Args)
   kind, _ := command.Answer(dryRun)
   if kind == "" { kind = contract.ResultObject }
   if kind == contract.ResultText && a.Expected.Exit == 0 && (len(a.Expected.Fields) != 0 || len(a.Equal) != 0) {
    fail("preflight", "a text command cannot expect JSON fields or equal checks")
   }
   if a.Expected.Exit != 0 && a.Expected.Code == "" && !(kind == contract.ResultReport && !dryRun && a.Expected.Exit == int(contract.ExitHuman)) {
    fail("preflight", "a non-zero exit without code requires a report command expecting exit 78")
   }
   runs++
   dir := filepath.Join(in.Target, fmt.Sprintf("run-%d", runs))
   if err := os.Mkdir(dir, 0o700); err != nil { fail("setup", err.Error()) }
   for name := range in.Fixtures {
    folder := name
    if !strings.HasSuffix(name, "/") { folder = path.Dir(name) }
    if err := os.MkdirAll(filepath.Join(dir, folder), 0o700); err != nil { fail("setup", err.Error()) }
    if strings.HasSuffix(name, "/") { continue }
    data, err := os.ReadFile(filepath.Join(in.Target, "fixtures", name)); if err != nil { fail("setup", err.Error()) }
    if err := os.WriteFile(filepath.Join(dir, name), data, 0o600); err != nil { fail("setup", err.Error()) }
   }
   ctx, cancel := context.WithTimeout(t.Context(), in.Timeout)
   argv := append([]string{in.Executable}, a.Args...)
   var models []string
   above := map[string]bool{}
   for name, source := range in.Models {
    place := filepath.Join(dir, name)
    if err := os.MkdirAll(filepath.Dir(place), 0o700); err != nil { fail("setup", err.Error()) }
    if err := os.WriteFile(place, nil, 0o600); err != nil { fail("setup", err.Error()) }
    models = append(models, "--ro-bind", source, place)
    for p := path.Dir(name); p != "."; p = path.Dir(p) { above[filepath.Join(dir, p)] = true }
   }
   var mounts []string
   for _, p := range slices.Sorted(maps.Keys(above)) { mounts = append(mounts, "--bind", p, p) }
   models = append(mounts, models...)
   if len(in.Sandbox) > 0 { argv = slices.Concat(in.Sandbox, []string{"--bind", dir, dir}, models, []string{"--chdir", dir, "--"}, argv) }
   cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
   cmd.Dir, cmd.Env = dir, in.Env
   var stderr bytes.Buffer; cmd.Stderr = &stderr
   out, err := cmd.Output()
   ctxErr := ctx.Err()
   cancel()
   got := outcome{Fields: map[string]any{}}
   if err != nil {
    if errors.Is(ctxErr, context.DeadlineExceeded) {
     fail("timeout", fmt.Sprintf("command timed out after %s", in.Timeout))
    }
    var exited *exec.ExitError
    if !errors.As(err, &exited) || exited.ExitCode() < 0 { fail("exec", "provider could not execute") }
    got.Exit = exited.ExitCode()
   }
   eqDigest, eqMatched := "", false
   if kind == contract.ResultText && got.Exit == 0 {
    if stderr.Len() != 0 { fail("answer", "invalid provider answer: unexpected stderr on exit 0") }
   } else {
    lines := bytes.Split(bytes.TrimSpace(stderr.Bytes()), []byte("\n"))
    reply := contract.Reply{Exit: got.Exit, Stdout: out, Last: lines[len(lines)-1]}
    answer, err := contract.CheckAnswer(m, kind, reply)
    if err != nil {
     var re *contract.RuleError
     if errors.As(err, &re) { fail("answer", "invalid provider answer: "+re.Rule) }
     fail("answer", "invalid provider answer")
    }
    if got.Exit == 0 && stderr.Len() != 0 { fail("answer", "invalid provider answer: unexpected stderr on exit 0") }
    onStdout := reply.OnStdout(kind)
    validator, err := validatorFor(validators, command, dryRun, kind == contract.ResultReport && onStdout)
    if err != nil { fail("answer_schema", err.Error()) }
    if validator != nil {
     if err := validator.Validate(answer.Line); err != nil { fail("answer_schema", sanitizeSchemaError(err)) }
    }
    var fields map[string]json.RawMessage
    if json.Unmarshal(answer.Line, &fields) != nil { fail("answer", "invalid result") }
    if got.Exit != 0 && !onStdout {
     var problems []map[string]json.RawMessage
     if json.Unmarshal(fields["errors"], &problems) != nil || len(problems) != 1 || json.Unmarshal(problems[0]["code"], &got.Code) != nil || got.Code == "" {
      fail("refusal", "expected one refusal")
     }
    }
    if got.Exit == a.Expected.Exit && got.Code == a.Expected.Code {
     for name := range a.Expected.Fields {
      var value any
      if json.Unmarshal(fields[name], &value) != nil { fail("fields", "missing field "+name) }
      switch value.(type) { case float64, bool: got.Fields[name] = value; default: fail("fields", "missing field "+name) }
     }
     var eqErr error
     eqDigest, eqMatched, eqErr = checkEqual(a.Equal, answer.Line)
     if eqErr != nil { fail("equal", eqErr.Error()) }
    }
   }
   folders := map[string]bool{".": true}
   declare := func(name string, exists bool) {
    if strings.HasSuffix(name, "/") { folders[path.Clean(name)] = true }
    for p := path.Dir(path.Clean(name)); exists && p != "."; p = path.Dir(p) { folders[p] = true }
   }
   for name := range in.Fixtures { declare(name, true) }
   for name := range in.Models { declare(name, true) }
   for name, want := range a.Expected.Files { declare(name, want.Exists) }
   if err := filepath.WalkDir(dir, func(p string, e fs.DirEntry, err error) error {
    if err != nil { return err }
    name, err := filepath.Rel(dir, p); if err != nil { return err }
    _, fixture := in.Fixtures[name]; _, expected := a.Expected.Files[name]
    if _, model := in.Models[name]; model && e.Type().IsRegular() {
     info, err := e.Info()
     if err == nil && info.Size() != 0 { err = errors.New("the place of a model changed") }
     return err
    }
    if e.IsDir() && !folders[name] || !e.IsDir() && (!e.Type().IsRegular() || !fixture && !expected) { return errors.New("undeclared entry in the assertion folder") }
    return nil
   }); err != nil { fail("tree", err.Error()) }
   for name := range in.Models {
    if _, err := os.Lstat(filepath.Join(dir, name)); err != nil { fail("models", "the place of a model changed") }
   }
   state := func(name string, want file) file {
    if strings.HasSuffix(name, "/") {
     if want.SHA256 != "" { fail("files", name+": SHA256 not allowed on folder") }
     info, err := os.Lstat(filepath.Join(dir, name))
     if err != nil && !errors.Is(err, fs.ErrNotExist) { fail("files", err.Error()) }
     return file{Exists: err == nil && info.IsDir()}
    }
    if !want.Exists && want.SHA256 != "" { fail("files", name+": SHA256 requires Exists") }
    exists, pref, fileDigest, err := inspectFile(filepath.Join(dir, name), len(want.Prefix)/2)
    if err != nil { fail("files", err.Error()) }
    if !exists { return file{} }
    out := file{Exists: true, Prefix: pref, Same: in.Fixtures[name] == fileDigest}
    if want.SHA256 != "" { out.SHA256 = fileDigest }
    return out
   }
   for name := range in.Fixtures {
    got := state(name, file{})
    if _, expected := a.Expected.Files[name]; !expected && !got.Same && !(strings.HasSuffix(name, "/") && got.Exists) { fail("fixtures", "fixture changed") }
   }
   for name, want := range a.Expected.Files {
    if got.Files == nil { got.Files = map[string]file{} }
    got.Files[name] = state(name, want)
   }
   audit := sha256.New(); audit.Write(out); audit.Write([]byte{0}); audit.Write(stderr.Bytes())
   raw, err := json.Marshal(observation{Job: a.Job, ID: a.ID, Observed: got, AuditSHA256: fmt.Sprintf("%x", audit.Sum(nil)), EqualDigest: eqDigest, EqualMatched: eqMatched})
   if err != nil { fail("observation", err.Error()) }
   t.Log("DISTILL_OBSERVATION " + strings.TrimSpace(string(raw)))
  }
 }) }
}
`
