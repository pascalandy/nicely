package skill

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// The provider review of .agents/skills/distill-a-provider/review.md is a list of checks that a
// reviewer runs as commands, such as rg searches. A search that misses its
// defect lets the review pass a provider that it must refuse. dbae1100,
// 5c8f204d, and dca6b5c2 corrected such searches (class K06 of the census).
// TestEachReviewCheckFindsItsPlantedDefect runs each search of the review on
// the planted provider of testdata/review. Each check must report its defect,
// and must not report the look-alike line beside it. proveReview decides the
// verdict of each check through one table, and vetSearch runs only a
// read-only search, never a shell, because review.md is a document.

// reviewCase is what the commands of one check print on the planted provider.
// Each string of must and mustNot is a part of one line of that output.
type reviewCase struct {
	must, mustNot []string
}

// reviewCases holds a case for each check of the review that runs rg or awk.
var reviewCases = map[string]reviewCase{
	// 5c8f204d: a search of the whole manifest also gave the name of each command.
	"The name is the tool":       {must: []string{`name = "demo"`}, mustNot: []string{`name = "run"`}},
	"Own codes carry the prefix": {must: []string{`12:code = "QUOTA_LOW"`}},
	// dbae1100: the example glob client/** kept the files of the client in the search.
	"No call outside the client": {
		must:    []string{`handler.go:6:`, `handler.go:13:`, `handler.go:17:`, `worker.ts:6:`, `worker.ts:7:`, `worker.ts:8:`, `worker.ts:9:`, `worker.ts:10:`},
		mustNot: []string{`client.go`},
	},
	"Answers are typed": {must: []string{`worker.ts:1:`, `worker.ts:4:`, `worker.ts:5:`}},
	"The map lives in the client": {
		must:    []string{`handler.go:21:`, `worker.ts:11:`, `worker.ts:12:`, `worker.ts:13:`},
		mustNot: []string{`client.go`},
	},
	"No match on free text at a call site": {must: []string{`handler.go:18:`, `handler.go:27:`, `worker.ts:14:`, `worker.ts:15:`, `worker.ts:16:`, `worker.ts:17:`}},
	"Each own code is declared and tested": {must: []string{`DEMO_UNDECLARED`, `DEMO_QUOTA`}},
	// dbae1100: the search of TEMPORARY missed contract.Temporary in Go.
	"Exit 75 keeps retry safety": {must: []string{`handler.go:19:`, `handler.go:28:`}},
	// dbae1100: the search missed errors.New and a TypeScript message.
	"Text lives in the catalog": {must: []string{`handler.go:22:`, `handler.go:30:`, `worker.ts:2:`, `worker.ts:18:`}},
	// dca6b5c2: the search needed a space after python, so "python3" passed.
	"Python runs through uv":          {must: []string{`4:[programs.python3]`, `handler.go:17:`}},
	"Each ephemeral runner is pinned": {must: []string{`worker.ts:3:`}},
	"A delete or an overwrite needs a confirmation": {
		must: []string{`19:name = "delete"`, `25:name = "remove"`, `28:name = "overwrite"`, `31:name = "purge"`, `32:summary = "Replace the file"`},
	},
	"Each recorded command survives a kill": {must: []string{`16:recorded = true`, `run_boundary.txt`}},
	"No key in the repository":              {must: []string{`handler.go:25:`}},
	"No key in a flag":                      {must: []string{`22:name = "api-Key"`}},
	"Each assertion can fail":               {must: []string{`live.test.ts:1:`, `live.test.ts:2:`, `live.test.ts:3:`, `live.test.ts:4:`, `live.test.ts:6:`}},
	"Each wait is bounded":                  {must: []string{`handler.go:24:`, `worker.ts:19:`, `worker.ts:20:`, `worker.ts:21:`, `worker.ts:22:`, `worker.ts:23:`, `worker.ts:24:`}},
}

// reviewExempt holds each check that runs a command which this test cannot
// run on a planted provider, with the reason.
var reviewExempt = map[string]string{
	"The provider stays in its folder":   "it reads the history of a branch with git",
	"Describe answers":                   "it runs an installed ncly",
	"Programs can be installed":          "it runs an installed ncly",
	"A clean PATH fails with a fix":      "it runs an installed ncly",
	"The skill teaches when":             "it runs an installed ncly",
	"The checks stay offline":            "it runs just check of the checkout",
	"The live tests pass":                "it calls the test target of the tool",
	"Human output and dry-run readiness": "it runs an installed ncly and a selected upstream program",
	"Offline tests actually execute":     "it runs the candidate provider's Go tests",
	"Created files respect the umask":    "it runs each candidate command that creates a file",
}

var (
	// reviewClient reads the example glob that the review gives for <client>,
	// which a reviewer copies. At the parent of dbae1100, it was client/**.
	reviewClient     = regexp.MustCompile("`<client>` is the glob [^`]*such as `([^`]+)`")
	reviewCheck      = regexp.MustCompile(`^- \*\*(.+?)\.\*\* (.*)$`)
	reviewCommand    = regexp.MustCompile("`((?:rg|awk|jq|yq|git|ncly|just|env|go|comm|sort|NCLY_TEST_TARGET=\\S*) [^`]*)`")
	reviewRunCommand = regexp.MustCompile("(?i)\\brun\\s+`([^`]+)`(?:,?\\s*(?:then|and|or)\\s+`([^`]+)`)?")
)

func TestEachReviewCheckFindsItsPlantedDefect(t *testing.T) {
	for _, program := range []string{"rg", "awk"} {
		if _, err := exec.LookPath(program); err != nil {
			t.Fatalf("the review runs %s, which is missing: install it, such as brew install ripgrep", program)
		}
	}
	reviewDir := filepath.Join("..", "..", ".agents", "skills", "distill-a-provider")
	review, err := os.ReadFile(filepath.Join(reviewDir, "review.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(review), "[client and errors](review/client-errors.md)") {
		t.Fatal("review.md does not link the client and errors checks")
	}
	clientReview, err := os.ReadFile(filepath.Join(reviewDir, "review", "client-errors.md"))
	if err != nil {
		t.Fatal(err)
	}
	review = append(review, clientReview...)
	if !strings.Contains(string(review), "[prerequisites](review/prerequisites.md)") {
		t.Fatal("review.md does not link the prerequisites checks")
	}
	prerequisites, err := os.ReadFile(filepath.Join(reviewDir, "review", "prerequisites.md"))
	if err != nil {
		t.Fatal(err)
	}
	// The moved section keeps each of its checks. A check that runs no command has no case to miss it.
	for _, name := range []string{
		"Programs can be installed", "A clean PATH fails with a fix", "The install matches the tool graph",
		"Each install command shows who runs it", "Python runs through uv", "Each ephemeral runner is pinned", "A login has a probe",
	} {
		if !strings.Contains(string(prerequisites), "- **"+name+".**") {
			t.Fatalf("review/prerequisites.md lost the check %q", name)
		}
	}
	review = append(review, prerequisites...)
	if !strings.Contains(string(review), "[live tests](review/live.md)") {
		t.Fatal("review.md does not link the live test checks")
	}
	live, err := os.ReadFile(filepath.Join(reviewDir, "review", "live.md"))
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{
		"Offline tests actually execute", "Results match the promised content", "Each tested row has its own evidence",
		"Each failure path asserts a code",
		"Each assertion can fail", "Each wait is bounded", "The checks stay offline", "The live tests pass",
		"The test target is clean", "Each blocked row is real",
	} {
		if !strings.Contains(string(live), "- **"+name+".**") {
			t.Fatalf("review/live.md lost the check %q", name)
		}
	}
	review = append(review, live...)
	planted, err := filepath.Abs(filepath.Join("testdata", "review"))
	if err != nil {
		t.Fatal(err)
	}
	client := reviewClient.FindStringSubmatch(string(review))
	if client == nil {
		t.Fatal("review.md gives no example glob for <client>")
	}
	in := reviewInput{
		review: string(review), glob: strings.ReplaceAll(client[1], "<tool>", "demo"), root: planted,
		cases: reviewCases, exempt: reviewExempt,
	}
	for _, v := range proveReview(in) {
		if !passes(v.at) {
			t.Errorf("the check %q: %s", v.title, v.why)
		}
	}
}
