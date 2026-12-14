package live

// The isolated harness uses the pinned SDK and emits observations from actual commands.
// It never reads caller credentials or accepts pre-recorded test events.
const harness = `package liveharness
import (
 "bytes"
 "crypto/sha256"
 "encoding/json"
 "errors"
 "fmt"
 "github.com/pascalandy/nicely/sdk/contract"
 "os"
 "os/exec"
 "strings"
 "testing"
 "time"
 "context"
)
type outcome struct { Exit int; Code string; Fields map[string]any }
type assertion struct { Job, ID string; Args []string; Expected outcome }
type testCase struct { ID string; Skip bool; Assertions []assertion }
type input struct { Executable, Target string; Env []string; Hashes map[string]string; Cases []testCase }
type observation struct { Job, ID string; Observed outcome; AuditSHA256 string }
func TestDistill(t *testing.T) {
 raw, err := os.ReadFile("input.json"); if err != nil { t.Fatal(err) }
 var in input; if err := json.Unmarshal(raw, &in); err != nil { t.Fatal(err) }
 manifest,err:=os.ReadFile(in.Executable+".toml"); if err!=nil{t.Fatal(err)}
 m,err:=contract.ParseManifest(manifest,"qpdf");if err!=nil{t.Fatal(err)}
 for _, c := range in.Cases { t.Run(c.ID, func(t *testing.T) {
  if c.Skip { t.Skip("required case disabled") }
  for _, a := range c.Assertions {
   for path, want := range in.Hashes {
    data, err := os.ReadFile(path)
    info, statErr := os.Lstat(path)
    if err != nil || statErr != nil || !info.Mode().IsRegular() || fmt.Sprintf("%x",sha256.Sum256(data)) != want { t.Fatal("artifact changed") }
   }
   ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
   cmd := exec.CommandContext(ctx, in.Executable, a.Args...)
   cmd.Dir, cmd.Env = in.Target, in.Env
   var stderr bytes.Buffer; cmd.Stderr = &stderr
   out, err := cmd.Output(); cancel()
   got := outcome{Fields: map[string]any{}}
   if err != nil {
    var exited *exec.ExitError
    if !errors.As(err, &exited) || exited.ExitCode() < 0 { t.Fatal("provider could not execute") }
    got.Exit = exited.ExitCode()
   }
   lines:=bytes.Split(bytes.TrimSpace(stderr.Bytes()),[]byte("\n"))
   answer,err:=contract.CheckAnswer(m,contract.ResultObject,contract.Reply{Exit:got.Exit,Stdout:out,Last:lines[len(lines)-1]})
   if err!=nil || got.Exit==0 && stderr.Len()!=0 { t.Fatal("invalid provider answer") }
   // Match the SDK's exact JSON keys. Go struct fields also match keys with different case.
   var fields map[string]json.RawMessage
   if json.Unmarshal(answer.Line,&fields)!=nil {t.Fatal("invalid result")}
   if got.Exit!=0 {
    var problems []map[string]json.RawMessage
    if json.Unmarshal(fields["errors"],&problems)!=nil || len(problems)!=1 || json.Unmarshal(problems[0]["code"],&got.Code)!=nil || got.Code=="" {
     t.Fatal("expected one refusal")
    }
   } else {
    var pages *float64
    if json.Unmarshal(fields["pages"],&pages)!=nil || pages==nil {t.Fatal("missing page count")}
    got.Fields["pages"]=*pages
   }
   audit := sha256.New(); audit.Write(out); audit.Write([]byte{0}); audit.Write(stderr.Bytes())
   raw, err := json.Marshal(observation{a.Job, a.ID, got, fmt.Sprintf("%x",audit.Sum(nil))})
   if err != nil { t.Fatal(err) }
   t.Log("DISTILL_OBSERVATION " + strings.TrimSpace(string(raw)))
  }
 }) }
}
`
