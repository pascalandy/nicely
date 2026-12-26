package client

import (
	"context"
	"io"
	"os"
	"strings"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
)

// EncryptRequest encrypts one file to each named key.
type EncryptRequest struct {
	Target
	Recipients, RecipientsFiles, Identities []string
	Armor                                   bool
}

// EncryptResult describes the new file, or the file that a dry run plans.
type EncryptResult struct {
	Sealed
	InputBytes, Written int64
	Overwrite           bool
	// Skipped counts the keys of the recipients files that age does not support.
	Skipped int
}

// Encrypt writes a file that each recipient can open.
func (c Client) Encrypt(ctx context.Context, call provider.Call, r EncryptRequest) (EncryptResult, error) {
	if err := c.check(ctx, call, "age"); err != nil {
		return EncryptResult{}, err
	}
	if len(r.Recipients)+len(r.RecipientsFiles)+len(r.Identities) == 0 {
		return EncryptResult{}, invalid("recipient", "no recipient")
	}
	j := job{Target: r.Target, args: []string{"--encrypt"}, env: environment()}
	for _, value := range r.Recipients {
		if strings.Contains(strings.ToUpper(value), "AGE-SECRET-KEY-") {
			return EncryptResult{}, fail(CodeInvalidRecipient, "recipient_secret", r.Input)
		}
		j.args = append(j.args, "--recipient", value)
	}
	for _, file := range r.RecipientsFiles {
		j.args, j.keys = append(j.args, "--recipients-file", platform.FileArg(file)), append(j.keys, file)
	}
	for _, file := range r.Identities {
		j.args, j.keys = append(j.args, "--identity", platform.FileArg(file)), append(j.keys, file)
	}
	return c.encrypt(ctx, call, j, r.Armor)
}

// EncryptPassphrase writes a file that the passphrase opens.
func (c Client) EncryptPassphrase(ctx context.Context, call provider.Call, t Target, p Passphrase, armor bool) (EncryptResult, error) {
	if err := c.check(ctx, call, "age", batchpass); err != nil {
		return EncryptResult{}, err
	}
	if p.Factor < 1 || p.Factor > 22 {
		return EncryptResult{}, invalid("work_factor", "--work-factor must be from 1 to 22")
	}
	env, err := p.environ("AGE_PASSPHRASE_WORK_FACTOR")
	if err != nil {
		return EncryptResult{}, err
	}
	j := job{Target: t, args: []string{"--encrypt", "-j", "batchpass"}, env: env, keys: []string{p.File}}
	res, err := c.encrypt(ctx, call, j, armor)
	if err == nil && res.WorkFactor != p.Factor {
		return res, fail(contract.Runtime, "runtime", t.Input)
	}
	return res, err
}

func (c Client) encrypt(ctx context.Context, call provider.Call, j job, armor bool) (EncryptResult, error) {
	var res EncryptResult
	if armor {
		j.args = append(j.args, "--armor")
	}
	if err := j.prepare(); err != nil {
		return res, err
	}
	res.InputBytes, res.Overwrite = j.size, j.overwrites()
	verify := func(want int64) func(io.Reader) error {
		return func(r io.Reader) error {
			sealed, err := readSealed(r)
			if err != nil || sealed.Content != want || sealed.Armor != armor || len(sealed.Types) == 0 {
				return fail(contract.Runtime, "runtime", j.Input)
			}
			res.Sealed = sealed
			return nil
		}
	}
	if j.DryRun {
		// Encrypting nothing with the same keys proves the keys, and reads no content.
		var sample strings.Builder
		e, err := c.stream(ctx, call, j, os.DevNull, &sample)
		if err != nil {
			return res, err
		}
		res.Skipped = len(skipped.FindAll(e.Stderr, -1))
		return res, verify(0)(strings.NewReader(sample.String()))
	}
	written, e, err := c.publish(ctx, call, j, verify(j.size))
	res.Written, res.Skipped = written, len(skipped.FindAll(e.Stderr, -1))
	return res, err
}
