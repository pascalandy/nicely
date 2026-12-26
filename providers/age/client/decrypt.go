package client

import (
	"context"
	"io"
	"os"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
)

// DecryptResult describes the encrypted file and its content.
type DecryptResult struct {
	Sealed
	InputBytes int64
	Overwrite  bool
}

// Decrypt opens a file with the first identity that matches.
func (c Client) Decrypt(ctx context.Context, call provider.Call, t Target, identities []string) (DecryptResult, error) {
	if err := c.check(ctx, call, "age"); err != nil {
		return DecryptResult{}, err
	}
	if len(identities) == 0 {
		return DecryptResult{}, invalid("identity", "no identity file")
	}
	j := job{Target: t, args: []string{"--decrypt"}, env: environment(), keys: identities}
	for _, file := range identities {
		j.args = append(j.args, "--identity", platform.FileArg(file))
	}
	return c.decrypt(ctx, call, j)
}

// DecryptPassphrase opens a file that a passphrase protects.
func (c Client) DecryptPassphrase(ctx context.Context, call provider.Call, t Target, p Passphrase) (DecryptResult, error) {
	if err := c.check(ctx, call, "age", batchpass); err != nil {
		return DecryptResult{}, err
	}
	if p.Factor < 1 || p.Factor > 30 {
		return DecryptResult{}, invalid("max_work_factor", "--max-work-factor must be from 1 to 30")
	}
	env, err := p.environ("AGE_PASSPHRASE_MAX_WORK_FACTOR")
	if err != nil {
		return DecryptResult{}, err
	}
	return c.decrypt(ctx, call, job{Target: t, args: []string{"--decrypt", "-j", "batchpass"}, env: env, keys: []string{p.File}})
}

func (c Client) decrypt(ctx context.Context, call provider.Call, j job) (DecryptResult, error) {
	var res DecryptResult
	if err := j.prepare(); err != nil {
		return res, err
	}
	res.InputBytes, res.Overwrite = j.size, j.overwrites()
	// compare takes the size of the decrypted content.
	compare := func(size int64) error {
		var err error
		if res.Sealed, err = readFile(j.Input); err != nil || res.Content != size {
			return fail(contract.Runtime, "runtime", j.Input)
		}
		return nil
	}
	if !j.DryRun {
		_, _, err := c.publish(ctx, call, j, func(r io.Reader) error {
			size, err := io.Copy(io.Discard, r)
			if err != nil {
				return err
			}
			return compare(size)
		})
		return res, err
	}
	// A dry run decrypts everything and keeps nothing, so it finds a wrong key and any damage.
	var count counter
	if _, err := c.stream(ctx, call, j, j.Input, &count); err != nil {
		return res, err
	}
	if count == 0 {
		return res, fail(CodeEmptyOutput, "empty_output", j.Input)
	}
	return res, compare(int64(count))
}

func readFile(path string) (Sealed, error) {
	f, err := os.Open(path)
	if err != nil {
		return Sealed{}, err
	}
	defer func() { _ = f.Close() }()
	return readSealed(f)
}

// counter counts bytes and keeps none.
type counter int64

func (c *counter) Write(p []byte) (int, error) {
	*c += counter(len(p))
	return len(p), nil
}
