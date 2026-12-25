package client

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Rule says how each name changes. Find and Replace come first, then Case.
type Rule struct {
	Find, Replace          string
	HasFind, HasReplace    bool
	Regex, All, IgnoreCase bool
	Case                   string
}

const noGroup = "ncly: the pattern has no such group"

func usage(hint, detail string) error { return &UsageError{Hint: hint, Detail: detail} }

func plain(text string) bool {
	return utf8.ValidString(text) && !strings.ContainsFunc(text, unicode.IsControl)
}

// quote gives a Perl string literal, in which Perl expands nothing.
func quote(text string) string {
	return "'" + strings.NewReplacer(`\`, `\\`, `'`, `\'`).Replace(text) + "'"
}

func (r Rule) check() error {
	switch {
	case !r.HasFind && r.Case == "":
		return usage("rule", "give --find with --replace, or --case")
	case r.HasFind != r.HasReplace:
		return usage("rule", "--find and --replace go together")
	case r.HasFind && r.Find == "":
		return usage("rule", "--find is empty")
	case !r.HasFind && (r.Regex || r.All || r.IgnoreCase):
		return usage("rule", "--regex, --all, and --ignore-case need --find")
	case r.Case != "" && r.Case != "lower" && r.Case != "upper":
		return usage("rule", "--case is lower or upper")
	case !plain(r.Find) || !plain(r.Replace):
		return usage("rule", "--find and --replace take no control character")
	}
	return nil
}

// expression builds the Perl code that changes the last part of a path. Texts of the caller stay in string
// literals, and Perl refuses code inside a pattern that comes from a variable. The tool runs in the C locale,
// so the code decodes and encodes the names itself.
func (r Rule) expression() (string, error) {
	if err := r.check(); err != nil {
		return "", err
	}
	var b strings.Builder
	b.WriteString(`my ($d,$n)=m{\A(.*/)?([^/]*)\z}s; $d=q() unless defined $d; utf8::decode($n); `)
	if r.HasFind {
		texts, groups, err := r.template()
		if err != nil {
			return "", err
		}
		pattern, flags := `$f`, ""
		if !r.Regex {
			pattern = `\Q$f\E`
		}
		if r.IgnoreCase {
			flags = "i"
		}
		quoted, highest := make([]string, len(texts)), 0
		value := "$t[0]"
		for i, text := range texts {
			quoted[i] = quote(text)
			if i > 0 {
				g := groups[i-1]
				highest = max(highest, g)
				value += fmt.Sprintf(".(defined $%d?$%d:q()).$t[%d]", g, g, i)
			}
		}
		fmt.Fprintf(&b, "my $f=%s; my @t=(%s); utf8::decode($_) for $f,@t; my $re=qr/%s/%s; ", quote(r.Find), strings.Join(quoted, ","), pattern, flags)
		check := ""
		if highest > 0 {
			check = fmt.Sprintf(`die qq(%s\n) if $#+<%d; `, noGroup, highest)
		}
		global := "e"
		if r.All {
			global = "ge"
		}
		fmt.Fprintf(&b, "$n=~s/$re/%s%s/%s; ", check, value, global)
	}
	switch r.Case {
	case "lower":
		b.WriteString("$n=lc $n; ")
	case "upper":
		b.WriteString("$n=uc $n; ")
	}
	b.WriteString("utf8::encode($n); $_=$d.$n;")
	return b.String(), nil
}

// template splits the replacement into the texts around its groups. In a regex, $1 to $9 name a group and $$ is a dollar.
func (r Rule) template() (texts []string, groups []int, err error) {
	if !r.Regex {
		return []string{r.Replace}, nil, nil
	}
	var text strings.Builder
	for i := 0; i < len(r.Replace); i++ {
		c := r.Replace[i]
		if c != '$' {
			text.WriteByte(c)
			continue
		}
		i++
		switch {
		case i < len(r.Replace) && r.Replace[i] == '$':
			text.WriteByte('$')
		case i < len(r.Replace) && r.Replace[i] >= '1' && r.Replace[i] <= '9':
			texts, groups = append(texts, text.String()), append(groups, int(r.Replace[i]-'0'))
			text.Reset()
		default:
			return nil, nil, usage("replace", "a $ in --replace needs a group number from 1 to 9")
		}
	}
	return append(texts, text.String()), groups, nil
}
