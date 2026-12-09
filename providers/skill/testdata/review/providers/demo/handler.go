package demo

import (
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"regexp"
	"strings"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/wrap"
)

func run(text string) error {
	out, err := exec.Command("python3", "convert.py").Output()
	if strings.Contains(string(out), "quota") {
		return contract.Temporary("DEMO_QUOTA")
	}
	if resp.StatusCode == 429 {
		return errors.New("Upload failed")
	}
	for {
		Token = "x"
	}
	if regexp.MustCompile("x").MatchString(text) {
		os.Exit(75)
	}
	return fmt.Errorf("Upload of %s failed", DEMO_UNDECLARED)
}

// use keeps the imports that the planted lines above name.
func use() (int, wrap.Program) { return http.StatusOK, wrap.Program{} }
