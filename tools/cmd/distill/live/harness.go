package live

// The isolated harness uses the pinned SDK and emits observations from actual commands.
// It never reads caller credentials or accepts pre-recorded test events.
// Each assertion runs the command of its job in a fresh folder that holds a copy of every fixture.
// The sandbox gives the provider no network and no folder to write but that one.
const harness = `package liveharness
import (
 "bytes"
 "context"
 "crypto/sha256"
 "encoding/hex"
 "encoding/json"
 "errors"
 "fmt"
 "github.com/pascalandy/nicely/sdk/contract"
 "io/fs"
 "os"
 "os/exec"
 "path"
 "path/filepath"
 "slices"
 "strings"
 "testing"
 "time"
)
type file struct { Exists bool; Prefix string ` + "`json:\",omitempty\"`" + `; Same bool ` + "`json:\",omitempty\"`" + ` }
type outcome struct { Exit int; Code string; Fields map[string]any; Files map[string]file ` + "`json:\",omitempty\"`" + ` }
type assertion struct { Job, ID string; Args []string; Expected outcome }
type testCase struct { ID string; Skip bool; Assertions []assertion }
type input struct { Tool, Executable, Target, Sandbox string; Env, Visible, Scratch []string; Hashes, Fixtures, Commands map[string]string; Cases []testCase }
type observation struct { Job, ID string; Observed outcome; AuditSHA256 string }
func sum(data []byte) string { return fmt.Sprintf("%x", sha256.Sum256(data)) }
// declared returns the longest command that the manifest runs for these arguments.
func declared(m contract.Manifest, args []string) (found contract.Command, ok bool) {
 for _, c := range m.Commands {
  words := c.Path[1:]
  if m.Runs(c) && len(words) <= len(args) && slices.Equal(words, args[:len(words)]) && len(c.Path) > len(found.Path) { found, ok = c, true }
 }
 return found, ok
}
func TestDistill(t *testing.T) {
 raw, err := os.ReadFile("input.json"); if err != nil { t.Fatal(err) }
 var in input; if err := json.Unmarshal(raw, &in); err != nil { t.Fatal(err) }
 manifest,err:=os.ReadFile(in.Executable+".toml"); if err!=nil{t.Fatal(err)}
 m,err:=contract.ParseManifest(manifest,in.Tool);if err!=nil{t.Fatal(err)}
 runs := 0
 for _, c := range in.Cases { t.Run(c.ID, func(t *testing.T) {
  if c.Skip { t.Skip("required case disabled") }
  for _, a := range c.Assertions {
   for path, want := range in.Hashes {
    data, err := os.ReadFile(path)
    info, statErr := os.Lstat(path)
    if err != nil || statErr != nil || !info.Mode().IsRegular() || sum(data) != want { t.Fatal("artifact changed") }
   }
   command, ok := declared(m, a.Args)
   if !ok { t.Fatal("no declared command for the arguments") }
   if want, bound := in.Commands[a.Job]; bound && strings.Join(command.Path, " ") != want { t.Fatal("assertion must run the command of its job") }
   if command.Effects == nil || command.Effects.Network || command.Effects.Paid || len(command.Requires.Keys) != 0 { t.Fatal("only local commands are supported") }
   if command.Effects.UserWrites && a.Expected.Exit == 0 && len(a.Expected.Files) == 0 { t.Fatal("a command that writes needs an expected file") }
   runs++
   dir := filepath.Join(in.Target, fmt.Sprintf("run-%d", runs))
   if err := os.Mkdir(dir, 0o700); err != nil { t.Fatal(err) }
   for name := range in.Fixtures {
    folder := name
    if !strings.HasSuffix(name, "/") { folder = path.Dir(name) }
    if err := os.MkdirAll(filepath.Join(dir, folder), 0o700); err != nil { t.Fatal(err) }
    if strings.HasSuffix(name, "/") { continue }
    data, err := os.ReadFile(filepath.Join(in.Target, "fixtures", name)); if err != nil { t.Fatal(err) }
    if err := os.WriteFile(filepath.Join(dir, name), data, 0o600); err != nil { t.Fatal(err) }
   }
   ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
   argv := append([]string{in.Executable}, a.Args...)
   if in.Sandbox != "" {
    opts := []string{in.Sandbox, "--unshare-all", "--new-session", "--die-with-parent", "--proc", "/proc", "--dev", "/dev", "--tmpfs", "/tmp", "--setenv", "TMPDIR", "/tmp",
     "--ro-bind", "/usr", "/usr", "--symlink", "usr/lib", "/lib", "--symlink", "usr/lib64", "/lib64", "--symlink", "usr/bin", "/bin", "--symlink", "usr/sbin", "/sbin", "--ro-bind-try", "/etc/ld.so.cache", "/etc/ld.so.cache"}
    for _, path := range in.Visible { opts = append(opts, "--ro-bind", path, path) }
    for _, path := range in.Scratch { opts = append(opts, "--tmpfs", path) }
    argv = append(append(opts, "--bind", dir, dir, "--chdir", dir, "--"), argv...)
   }
   cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
   cmd.Dir, cmd.Env = dir, in.Env
   var stderr bytes.Buffer; cmd.Stderr = &stderr
   out, err := cmd.Output(); cancel()
   got := outcome{Fields: map[string]any{}}
   if err != nil {
    var exited *exec.ExitError
    if !errors.As(err, &exited) || exited.ExitCode() < 0 { t.Fatal("provider could not execute") }
    got.Exit = exited.ExitCode()
   }
   lines:=bytes.Split(bytes.TrimSpace(stderr.Bytes()),[]byte("\n"))
   answer,err:=contract.CheckAnswer(m,command.Result.Kind,contract.Reply{Exit:got.Exit,Stdout:out,Last:lines[len(lines)-1]})
   if err!=nil || got.Exit==0 && stderr.Len()!=0 { t.Fatal("invalid provider answer") }
   // Match the SDK's exact JSON keys. Go struct fields also match keys with different case.
   var fields map[string]json.RawMessage
   if json.Unmarshal(answer.Line,&fields)!=nil {t.Fatal("invalid result")}
   if got.Exit!=0 {
    var problems []map[string]json.RawMessage
    if json.Unmarshal(fields["errors"],&problems)!=nil || len(problems)!=1 || json.Unmarshal(problems[0]["code"],&got.Code)!=nil || got.Code=="" {
     t.Fatal("expected one refusal")
    }
   }
   for name := range a.Expected.Fields {
    var value any
    if json.Unmarshal(fields[name],&value)!=nil { t.Fatal("missing field "+name) }
    switch value.(type) { case float64, bool: got.Fields[name]=value; default: t.Fatal("missing field "+name) }
   }
   // An entry that the command leaves, at any depth, must be a fixture or an expected file.
   // A folder must be one of them, or lead to a fixture or to a file that the plan expects to exist.
   folders := map[string]bool{".": true}
   declare := func(name string, exists bool) {
    if strings.HasSuffix(name, "/") { folders[path.Clean(name)] = true }
    for p := path.Dir(path.Clean(name)); exists && p != "."; p = path.Dir(p) { folders[p] = true }
   }
   for name := range in.Fixtures { declare(name, true) }
   for name, want := range a.Expected.Files { declare(name, want.Exists) }
   // WalkDir follows no link, and a link is not a regular file. So no file below comes from another place.
   if err := filepath.WalkDir(dir, func(p string, e fs.DirEntry, err error) error {
    if err != nil { return err }
    name, err := filepath.Rel(dir, p); if err != nil { return err }
    _, fixture := in.Fixtures[name]; _, expected := a.Expected.Files[name]
    if e.IsDir() && !folders[name] || !e.IsDir() && (!e.Type().IsRegular() || !fixture && !expected) { return errors.New("undeclared entry in the assertion folder") }
    return nil
   }); err != nil { t.Fatal(err) }
   state := func(name string, size int) file {
    if strings.HasSuffix(name, "/") {
     info, err := os.Lstat(filepath.Join(dir, name))
     if err != nil && !errors.Is(err, fs.ErrNotExist) { t.Fatal(err) }
     return file{Exists: err == nil && info.IsDir()}
    }
    data, err := os.ReadFile(filepath.Join(dir, name))
    if errors.Is(err, fs.ErrNotExist) { return file{} }
    if err != nil { t.Fatal(err) }
    return file{Exists: true, Prefix: hex.EncodeToString(data[:min(size, len(data))]), Same: in.Fixtures[name] == sum(data)}
   }
   // A fixture that the assertion does not name must keep its bytes. A folder must stay.
   for name := range in.Fixtures {
    got := state(name, 0)
    if _, expected := a.Expected.Files[name]; !expected && !got.Same && !(strings.HasSuffix(name, "/") && got.Exists) { t.Fatal("fixture changed") }
   }
   for name, want := range a.Expected.Files {
    if got.Files == nil { got.Files = map[string]file{} }
    got.Files[name] = state(name, len(want.Prefix)/2)
   }
   audit := sha256.New(); audit.Write(out); audit.Write([]byte{0}); audit.Write(stderr.Bytes())
   raw, err := json.Marshal(observation{a.Job, a.ID, got, fmt.Sprintf("%x",audit.Sum(nil))})
   if err != nil { t.Fatal(err) }
   t.Log("DISTILL_OBSERVATION " + strings.TrimSpace(string(raw)))
  }
 }) }
}
`
