package eagle

import (
	"crypto/sha256"
	"fmt"
	"os"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/record"
)

func contains(xs []string, x string) bool {
	for _, v := range xs {
		if v == x {
			return true
		}
	}
	return false
}

func completeSavedItem(run *record.Run, item int) error {
	steps := run.Record.Items[item].Steps
	if len(steps) < 2 || steps[0].Status != record.StepCompleted || steps[1].Status != record.StepCompleted {
		return nil
	}
	return run.Complete(item, 1, []record.Artifact{}, map[string]any{"reused": true})
}

func fingerprint(s string) string { b := []byte(s); sum := sha256Sum(b); return fmt.Sprintf("%x", sum) }
func sha256Sum(b []byte) [32]byte { return sha256.Sum256(b) }
func httpProblem(err error) *contract.Problem {
	return &contract.Problem{Code: "EAGLE_HTTP_FAILED", Message: "Eagle or LM Studio request failed", Hint: "Check the local service and request timeout."}
}

func failed(p *contract.Problem, id string) contract.Outcome {
	o := contract.Outcome{Errors: []contract.Problem{*p}}
	if id != "" {
		o.Data = map[string]string{"run_id": id}
	}
	return o
}

func unsafe(id, why string) contract.Outcome {
	return failed(&contract.Problem{Code: "EAGLE_RESUME_UNSAFE", Message: why, Hint: "Inspect the Eagle item before resuming."}, id)
}

func version() string {
	if v := os.Getenv("NCLY_VERSION"); v != "" {
		return v
	}
	return "dev"
}
