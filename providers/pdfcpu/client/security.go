package client

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// Passwords names the files that hold the passwords of a protected PDF. An empty User means no user password.
type Passwords struct{ Owner, User, New string }

// check refuses a password file that nobody can read, and gives an empty file for an absent user password.
func (c *Client) check(p Passwords) (Passwords, error) {
	for _, file := range []string{p.Owner, p.User, p.New} {
		if file == "" {
			continue
		}
		if err := checkInput(file); err != nil {
			return p, err
		}
		c.inputs = append(c.inputs, file)
	}
	if p.User == "" {
		dir, err := c.folder()
		if err != nil {
			return p, err
		}
		p.User = filepath.Join(dir, "none")
		if err := os.WriteFile(p.User, nil, 0o600); err != nil {
			return p, broken(err.Error())
		}
	}
	return p, nil
}

func owner(file string) string { return "--opw-file=" + file }
func user(file string) string  { return "--upw-file=" + file }

// opens reports whether a PDF opens with these flags.
func (c *Client) opens(d Doc, auth ...string) (bool, error) {
	_, err := c.info(d.Path, auth, d.link)
	var own *Error
	if errors.As(err, &own) && (own.Code == CodePasswordWrong || own.Code == CodePasswordRequired) {
		return false, nil
	}
	return err == nil, err
}

// filled refuses an empty owner password, which pdfcpu does not accept.
func filled(file string) error {
	data, err := os.ReadFile(file)
	if err != nil {
		return broken(err.Error())
	}
	if len(strings.TrimRight(string(data), "\r\n")) == 0 {
		return usage("password", file)
	}
	return nil
}

func (c *Client) protect(w *Written) error {
	open, err := c.opens(w.Doc)
	if err != nil {
		return err
	}
	if !w.Doc.Info.Encrypted {
		return broken("protection of the new PDF")
	}
	w.Facts["needs_password"] = !open
	return samePages(w)
}

// Encrypt protects a PDF with AES-256.
// pdfcpu encrypt gives the print permission also for none, so the client sets the permissions in a second call.
func (c *Client) Encrypt(e Edit, p Passwords, permissions string) (Written, error) {
	p, err := c.check(p)
	if err == nil {
		err = filled(p.Owner)
	}
	if err != nil {
		return Written{}, err
	}
	d, err := c.Open(e.Source)
	if err != nil {
		return Written{}, recode(err, CodePasswordRequired, CodeEncrypted, e.Source)
	}
	if d.Info.Encrypted {
		return Written{}, fail(CodeEncrypted, e.Source)
	}
	auth := []string{owner(p.Owner), user(p.User)}
	return c.newPDF(e.Target, []string{e.Source, p.Owner, p.User}, auth, func(out string) error {
		first := out + ".first.pdf"
		if _, err := c.must(e.Source, line([]string{"encrypt"}, auth, d.link, first)...); err != nil {
			return err
		}
		_, err := c.must(e.Source, line([]string{"permissions", "set", "--perm=" + permissions}, auth, first, out)...)
		return err
	}, func(w *Written) error {
		w.Before = d
		if err := c.permitted(w, permissions); err != nil {
			return err
		}
		return c.protect(w)
	})
}

// Decrypt drops the protection. Password is a file that holds the owner or the user password, or nothing.
func (c *Client) Decrypt(e Edit, password string) (Written, error) {
	auth, err := Password(password)
	if err != nil {
		return Written{}, err
	}
	if password != "" {
		c.inputs = append(c.inputs, password)
	}
	d, err := c.Open(e.Source, auth...)
	if err != nil {
		return Written{}, err
	}
	if !d.Info.Encrypted {
		return Written{}, fail(CodeNotEncrypted, e.Source)
	}
	return c.editDoc(e.Target, d, nil, func(d Doc, out string) ([]string, error) {
		return line([]string{"decrypt"}, auth, d.link, out), nil
	}, func(w *Written) error {
		if w.Doc.Info.Encrypted {
			return broken("protection of the new PDF")
		}
		return samePages(w)
	})
}

// ChangePassword replaces the owner or the user password. It needs both current passwords.
func (c *Client) ChangePassword(e Edit, p Passwords, ofOwner bool) (Written, error) {
	p, err := c.check(p)
	if err == nil && ofOwner {
		err = filled(p.New)
	}
	if err != nil {
		return Written{}, err
	}
	d, err := c.protected(e.Source, p)
	if err != nil {
		return Written{}, err
	}
	command, flags := "changeupw", []string{owner(p.Owner), "--upwold-file=" + p.User, "--upwnew-file=" + p.New}
	after, old := []string{owner(p.Owner), user(p.New)}, p.User
	if ofOwner {
		command, flags = "changeopw", []string{user(p.User), "--opwold-file=" + p.Owner, "--opwnew-file=" + p.New}
		after, old = []string{owner(p.New), user(p.User)}, p.Owner
	}
	return c.editDoc(e.Target, d, after, func(d Doc, out string) ([]string, error) {
		return line([]string{command}, flags, d.link, out), nil
	}, func(w *Written) error {
		fresh, err := c.opens(w.Doc, owner(p.New), user(p.New))
		if err != nil {
			return err
		}
		stale, err := c.opens(w.Doc, owner(old), user(old))
		if err != nil {
			return err
		}
		if !fresh {
			return broken("password of the new PDF")
		}
		w.Facts["old_password_opens"] = stale
		return c.protect(w)
	})
}

// protected opens an encrypted PDF with both passwords.
func (c *Client) protected(path string, p Passwords) (Doc, error) {
	d, err := c.Open(path, owner(p.Owner), user(p.User))
	if err == nil && !d.Info.Encrypted {
		err = fail(CodeNotEncrypted, path)
	}
	return d, err
}

// Permissions says what a reader allows without the owner password. Bits is the number that pdfcpu shows.
type Permissions struct {
	Encrypted bool
	Bits      int
}

// Allows reports one permission bit by its number in the PDF standard.
func (p Permissions) Allows(bit int) bool { return !p.Encrypted || p.Bits>>(bit-1)&1 == 1 }

var permissionBits = regexp.MustCompile(`(?m)^permission bits: [01]{12} \(x([0-9A-F]{3})\)$`)

func (c *Client) permissions(d Doc) (Permissions, error) {
	r, err := c.must(d.Path, line([]string{"permissions", "list"}, d.auth, d.link)...)
	if err != nil {
		return Permissions{}, err
	}
	if strings.Contains(string(r.stdout), "\nFull access\n") && !d.Info.Encrypted {
		return Permissions{}, nil
	}
	m := permissionBits.FindSubmatch(r.stdout)
	if m == nil {
		return Permissions{}, broken("pdfcpu permissions list")
	}
	bits, err := strconv.ParseInt(string(m[1]), 16, 32)
	if err != nil {
		return Permissions{}, broken("pdfcpu permissions list")
	}
	return Permissions{Encrypted: true, Bits: int(bits)}, nil
}

// Permissions lists the access permissions of a PDF.
func (c *Client) Permissions(path, password string) (Permissions, error) {
	auth, err := Password(password)
	if err != nil {
		return Permissions{}, err
	}
	d, err := c.Open(path, auth...)
	if err != nil {
		return Permissions{}, err
	}
	return c.permissions(d)
}

func (c *Client) permitted(w *Written, permissions string) error {
	want := map[string]int{"none": 0, "print": 0x804, "all": 0xF3C}[permissions]
	got, err := c.permissions(w.Doc)
	if err != nil {
		return err
	}
	if !got.Encrypted || got.Bits != want {
		return broken("permissions of the new PDF")
	}
	w.Facts["permission_bits"] = got.Bits
	return nil
}

// SetPermissions changes the access permissions of a protected PDF.
func (c *Client) SetPermissions(e Edit, p Passwords, permissions string) (Written, error) {
	p, err := c.check(p)
	if err != nil {
		return Written{}, err
	}
	d, err := c.protected(e.Source, p)
	if err != nil {
		return Written{}, err
	}
	auth := []string{owner(p.Owner), user(p.User)}
	return c.editDoc(e.Target, d, auth, func(d Doc, out string) ([]string, error) {
		return line([]string{"permissions", "set", "--perm=" + permissions}, auth, d.link, out), nil
	}, func(w *Written) error {
		if err := c.permitted(w, permissions); err != nil {
			return err
		}
		return c.protect(w)
	})
}
