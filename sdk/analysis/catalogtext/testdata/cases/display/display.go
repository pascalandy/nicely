// Package display stands for sdk/tui and sdk/command: a library whose writer
// parameters always reach a human, with no caller of its own that proves it.
package display

import (
	"fmt"
	"io"

	"github.com/pascalandy/nicely/sdk/tui"
)

type Form struct{ out io.Writer }

func Ask(out io.Writer, prompt string) error { // want Ask:"func\\(sink\\[1\\]=4\\)"
	if _, err := io.WriteString(out, prompt); err != nil {
		return err
	}
	_, err := fmt.Fprintln(out, "Type the answer and press enter") // want "hardcoded English prose"
	return err
}

func BadPrompt(out io.Writer) error {
	return Ask(out, "Which file should ncly read") // want "hardcoded English prose"
}

func (f *Form) PrintNext() error {
	if _, err := fmt.Fprintln(f.out, "Run this command next time"); err != nil { // want "hardcoded English prose"
		return err
	}
	_, err := io.WriteString(tui.Output(f.out, true), "\n")
	return err
}
