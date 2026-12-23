package tui

import (
	"bufio"
	"context"
	"errors"
	"io"
	"slices"
	"strings"

	"github.com/charmbracelet/x/ansi"
	"golang.org/x/text/cases"
	"golang.org/x/text/language"
	"golang.org/x/text/unicode/norm"
)

// The styles of a confirmation, as Modes in contract.md describes it.
var (
	questionMark = ansi.Style{}.ForegroundColor(ansi.Cyan)
	question     = ansi.Style{}.Bold()
	choices      = ansi.Style{}.ForegroundColor(ansi.BrightBlack)
)

// Confirmation is a question that a human answers by typing a line, never
// by picking a button, with its text in the active language.
type Confirmation struct {
	Question string
	// Facts are what the answer rests on, each on a labeled line under the
	// question. An example is the path of a provider that a grant names.
	Facts []Fact
	// Choices shows the local answers and the default, such as [y/N] or [o/N].
	Choices string
	// Yes holds local answers that confirm, separated by commas, such as
	// "o, oui". Confirm always accepts "y" and "yes" as well.
	Yes string
}

// Fact is one fact of a confirmation: a label, such as Path, and its value.
type Fact struct {
	Label, Value string
}

// Confirm asks c on out and reads one line from in. It accepts any word in
// c.Yes and always accepts "y" and "yes", without case. Any other answer,
// an empty line, or EOF means no. Context cancellation returns its error.
func Confirm(ctx context.Context, in io.Reader, out io.Writer, noColor bool, c Confirmation) (bool, error) {
	yes := yesWords(c.Yes)
	if _, err := io.WriteString(Output(out, noColor), prompt(c)); err != nil {
		return false, err
	}
	line, err := readLine(ctx, in)
	if err != nil {
		// No Enter ended the line, so what follows starts its own.
		_, _ = io.WriteString(out, "\n")
		if errors.Is(err, io.EOF) {
			return false, nil
		}
		return false, err
	}
	return matchesYes(line, yes), nil
}

// prompt lays out c as Modes in contract.md describes. Without facts, Choices
// follows the question on the same line. With facts, labels align under the
// question, and Choices takes an indented line below them.
func prompt(c Confirmation) string {
	head := questionMark.Styled("?") + " " + question.Styled(c.Question)
	if len(c.Facts) == 0 {
		return head + " " + choices.Styled(c.Choices) + " "
	}
	width := 0
	for _, f := range c.Facts {
		width = max(width, ansi.StringWidth(f.Label))
	}
	var b strings.Builder
	b.WriteString(head + "\n")
	for _, f := range c.Facts {
		b.WriteString("  " + muted.Styled(f.Label) + strings.Repeat(" ", width-ansi.StringWidth(f.Label)+2) + f.Value + "\n")
	}
	b.WriteString("  " + choices.Styled(c.Choices) + " ")
	return b.String()
}

// yesWord holds both default and Turkish lowercased NFC forms of one answer.
type yesWord struct {
	lower   string
	turkish string
}

// normalizeAnswer trims whitespace, normalizes to NFC, and computes lowercase
// forms for standard Unicode and Turkish casing.
func normalizeAnswer(s string) yesWord {
	nfc := norm.NFC.String(strings.TrimSpace(s))
	return yesWord{
		lower:   norm.NFC.String(strings.ToLower(nfc)),
		turkish: norm.NFC.String(cases.Lower(language.Turkish).String(nfc)),
	}
}

// yesWords returns the accepted confirmation words, always including "y" and
// "yes" beside any comma-separated local words in list.
func yesWords(list string) []yesWord {
	words := []yesWord{normalizeAnswer("y"), normalizeAnswer("yes")}
	for word := range strings.SplitSeq(list, ",") {
		if word = strings.TrimSpace(word); word != "" {
			normalized := normalizeAnswer(word)
			if !slices.Contains(words, normalized) {
				words = append(words, normalized)
			}
		}
	}
	return words
}

// matchesYes reports whether line matches any accepted confirmation word.
func matchesYes(line string, words []yesWord) bool {
	if strings.TrimSpace(line) == "" {
		return false
	}
	answer := normalizeAnswer(line)
	for _, w := range words {
		if answer.lower == w.lower || answer.turkish == w.turkish {
			return true
		}
	}
	return false
}

// readLine reads one line from in without its line ending, or returns the
// error of ctx when ctx ends first. A signal ends the wait at once: the read
// that it abandons writes nothing, and the process ends right after.
func readLine(ctx context.Context, in io.Reader) (string, error) {
	type answer struct {
		line string
		err  error
	}
	done := make(chan answer, 1)
	go func() {
		line, err := bufio.NewReader(in).ReadString('\n')
		if errors.Is(err, io.EOF) && line != "" {
			err = nil
		}
		done <- answer{strings.TrimRight(line, "\r\n"), err}
	}()
	select {
	case a := <-done:
		return a.line, a.err
	case <-ctx.Done():
		return "", ctx.Err()
	}
}
