package client

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"syscall"

	"github.com/pascalandy/nicely/sdk/platform"
)

// Resolve only the private stage parent. Qt otherwise collapses a symlink followed by dot-dot before it opens the file.
func stagePath(path string) (string, error) {
	dir, file := filepath.Split(path)
	parent, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return "", err
	}
	return platform.FileArg(filepath.Join(parent, file)), nil
}

func (c *Client) Write() (int64, error) {
	var digest [32]byte
	produce := func(path string) error {
		stage, err := stagePath(path)
		if err != nil {
			return err
		}
		run := map[string]func(string) error{
			"db-create": c.Create, "db-edit": c.ChangePassword, "import": c.Import,
			"add": c.Add, "edit": c.Edit, "mv": c.Move, "mkdir": c.MakeGroup, "rm": c.Remove, "rmdir": c.RemoveGroup,
			"merge": c.Merge, "attachment-import": c.ImportAttachment, "attachment-rm": c.RemoveAttachment,
			"attachment-export": c.ExportAttachment, "export-xml": c.ExportXML, "export-csv": c.ExportCSV, "export-html": c.ExportHTML,
		}
		if err = run[c.job](stage); err != nil {
			return err
		}
		b, err := os.ReadFile(stage)
		if err != nil {
			return err
		}
		digest = sha256.Sum256(b)
		return nil
	}
	verify := func(r io.Reader) error {
		h := sha256.New()
		if _, err := io.Copy(h, r); err != nil || !bytes.Equal(h.Sum(nil), digest[:]) {
			return broken
		}
		return nil
	}
	n, err := c.Output.Publish(produce, verify)
	if errors.Is(err, fs.ErrExist) {
		return 0, Failure{Exists}
	}
	return n, err
}

func (c *Client) Create(path string) error { return c.database(path, "db-create", "-p", "--", path) }

func (c *Client) Import(path string) error {
	return c.database(path, "import", "-p", "--", platform.FileArg(c.args[0]), path)
}

func (c *Client) ChangePassword(path string) error {
	return c.database(path, "db-edit", "-p", "--", path)
}

func (c *Client) Add(path string) error { return c.database(path, "add", "-g", "--", path, c.args[1]) }

func (c *Client) Edit(path string) error {
	return c.database(path, "edit", "-t", c.args[2], "--", path, c.args[1])
}

func (c *Client) Move(path string) error {
	return c.database(path, "mv", "--", path, c.args[1], c.args[2])
}

func (c *Client) MakeGroup(path string) error {
	return c.database(path, "mkdir", "--", path, c.args[1])
}
func (c *Client) Remove(path string) error { return c.database(path, "rm", "--", path, c.args[1]) }
func (c *Client) RemoveGroup(path string) error {
	return c.database(path, "rmdir", "--", path, c.args[1])
}

func (c *Client) Merge(path string) error {
	return c.database(path, "merge", "-s", "--", path, platform.FileArg(c.args[1]))
}

func (c *Client) ImportAttachment(path string) error {
	return c.database(path, "attachment-import", "--", path, c.args[1], c.args[2], platform.FileArg(c.args[3]))
}

func (c *Client) RemoveAttachment(path string) error {
	return c.database(path, "attachment-rm", "--", path, c.args[1], c.args[2])
}

func (c *Client) database(path string, args ...string) error {
	c.scratch = path + ".attachment"
	input, unlock := c.password, c.password
	before := c.imported
	if c.job == "db-create" || c.job == "import" {
		input += unlock
	} else {
		if err := copyDatabase(c.args[0], path); err != nil {
			return err
		}
		var err error
		before, err = c.snapshot(path, unlock)
		if err != nil {
			return err
		}
		if err = c.checkTarget(before); err != nil {
			return err
		}
		if c.job == "db-edit" {
			input += c.next + c.next
			unlock = c.next
		}
	}
	if _, err := c.run(input, args...); err != nil {
		return err
	}
	after, err := c.snapshot(path, unlock)
	if err != nil {
		return err
	}
	if before == nil {
		if len(after.Nodes) != 0 {
			return broken
		}
	} else if !c.verifyChange(before, after) {
		return broken
	}
	if c.job == "attachment-import" {
		if err := c.verifyAttachment(path); err != nil {
			return err
		}
	}
	c.Stats = after.Stats
	c.Stats.Changed = before == nil || c.job == "import" || !maps.Equal(before.Nodes, after.Nodes) || !maps.Equal(before.Places, after.Places) || !sameVisible(before, after)
	if c.job == "db-edit" {
		c.Stats.Changed = unlock != c.password
	}
	return nil
}

func copyDatabase(src, dst string) error {
	f, err := os.Open(src)
	if err != nil {
		return invalid
	}
	defer func() { _ = f.Close() }()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, f)
	return errors.Join(err, out.Close())
}

// PrivateOutputs restricts new files in this provider process, including unencrypted exports.
func PrivateOutputs() { syscall.Umask(0o077) }
