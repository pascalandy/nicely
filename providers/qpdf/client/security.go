package client

import (
	"context"
	"strconv"
)

type EncryptReq struct {
	Input             string
	Output            string
	Bits              int
	UserPasswordFile  string
	OwnerPasswordFile string
	Accessibility     string
	Annotate          string
	Assemble          string
	Extract           string
	Form              string
	Modify            string
	ModifyOther       string
	Print             string
	UseAES            string
	ForceV4           bool
	CleartextMetadata bool
	AllowInsecure     bool
	StaticAESIV       bool
	Common            CommonOpts
}

type CopyEncryptionReq struct {
	Input              string
	Output             string
	Source             string
	SourcePasswordFile string
	Common             CommonOpts
}

// ValidateEncryptionOptions checks the key length and its supported options without reading passwords.
func ValidateEncryptionOptions(req EncryptReq) error {
	if req.Bits == 0 {
		req.Bits = 256
	}
	if err := ValidateBits(req.Bits); err != nil {
		return err
	}
	_, err := encryptOptions(req)
	return err
}

func (c *Client) Encrypt(ctx context.Context, req EncryptReq) (WriteResult, error) {
	if req.Bits == 0 {
		req.Bits = 256
	}
	if err := ValidateBits(req.Bits); err != nil {
		return WriteResult{}, err
	}
	options, err := encryptOptions(req)
	if err != nil {
		return WriteResult{}, err
	}
	userPassword, err := encryptionPassword(req.UserPasswordFile)
	if err != nil {
		return WriteResult{}, err
	}
	ownerPassword, err := encryptionPassword(req.OwnerPasswordFile)
	if err != nil {
		return WriteResult{}, err
	}
	if req.Bits == 256 && userPassword != "" && ownerPassword == "" && !req.AllowInsecure {
		return WriteResult{}, insecureOwnerPassword("qpdf requires a nonempty owner password for 256-bit encryption")
	}
	args := flag(nil, "static-aes-iv", req.StaticAESIV)
	args = append(args, "--encrypt")
	// qpdf expects password options before the key length.
	args = valueArg(args, "user-password", userPassword)
	args = valueArg(args, "owner-password", ownerPassword)
	args = append(args, "--bits="+strconv.Itoa(req.Bits))
	args = append(args, options...)
	return c.write(ctx, SimpleWriteReq{Input: req.Input, Output: req.Output, Common: req.Common}, append(args, "--")...)
}

func encryptionPassword(path string) (string, error) {
	if path == "" {
		return "", nil
	}
	return ReadPasswordFile(path)
}

func encryptOptions(req EncryptReq) ([]string, error) {
	var args []string
	for _, option := range []struct {
		name  string
		value string
		bits  int
	}{
		{"annotate", req.Annotate, 0},
		{"extract", req.Extract, 0},
		{"accessibility", req.Accessibility, 128},
		{"assemble", req.Assemble, 128},
		{"form", req.Form, 128},
		{"modify-other", req.ModifyOther, 128},
		{"use-aes", req.UseAES, 128},
	} {
		if option.value != "" && (req.Bits < option.bits || option.name == "use-aes" && req.Bits != 128) {
			return nil, invalidEncryptionOption(option.name)
		}
		if err := ValidateYN(option.name, option.value); err != nil {
			return nil, err
		}
		args = valueArg(args, option.name, option.value)
	}
	if req.Bits == 40 {
		if err := ValidateYN("modify", req.Modify); err != nil {
			return nil, err
		}
		if err := ValidateYN("print", req.Print); err != nil {
			return nil, err
		}
	} else {
		if err := validateOptionalChoice("modify", req.Modify, "none", "assembly", "form", "annotate", "all"); err != nil {
			return nil, err
		}
		if err := validateOptionalChoice("print", req.Print, "none", "low", "full"); err != nil {
			return nil, err
		}
	}
	if req.CleartextMetadata && req.Bits == 40 {
		return nil, invalidEncryptionOption("cleartext-metadata")
	}
	if req.ForceV4 && req.Bits != 128 {
		return nil, invalidEncryptionOption("force-V4")
	}
	if req.AllowInsecure && req.Bits != 256 {
		return nil, invalidEncryptionOption("allow-insecure")
	}
	args = valueArg(args, "modify", req.Modify)
	args = valueArg(args, "print", req.Print)
	args = flag(args, "cleartext-metadata", req.CleartextMetadata)
	args = flag(args, "force-V4", req.ForceV4)
	return flag(args, "allow-insecure", req.AllowInsecure), nil
}

func invalidEncryptionOption(name string) *UsageError {
	return &UsageError{Name: name, Reason: name + " is unavailable for the selected key length"}
}

func passwordArg(args []string, name, path string) ([]string, error) {
	if path == "" {
		return args, nil
	}
	password, err := ReadPasswordFile(path)
	if err != nil {
		return nil, err
	}
	return append(args, "--"+name+"="+password), nil
}

func (c *Client) Decrypt(ctx context.Context, req SimpleWriteReq) (WriteResult, error) {
	return c.write(ctx, req, "--decrypt")
}

func (c *Client) RemoveRestrictions(ctx context.Context, req SimpleWriteReq) (WriteResult, error) {
	return c.write(ctx, req, "--remove-restrictions")
}

func (c *Client) CopyEncryption(ctx context.Context, req CopyEncryptionReq) (WriteResult, error) {
	if req.Source == "" {
		return WriteResult{}, missing("source")
	}
	args, err := passwordArg([]string{"--copy-encryption=" + fileArg(req.Source)}, "encryption-file-password", req.SourcePasswordFile)
	if err != nil {
		return WriteResult{}, err
	}
	return c.write(ctx, SimpleWriteReq{Input: req.Input, Output: req.Output, Common: req.Common}, args...)
}

func (c *Client) Linearize(ctx context.Context, req SimpleWriteReq) (WriteResult, error) {
	return c.write(ctx, req, "--linearize")
}

// LinearizeWithPass1 stages both outputs until qpdf finishes successfully.
func (c *Client) LinearizeWithPass1(ctx context.Context, req SimpleWriteReq, pass1 string) (WriteResult, error) {
	if pass1 == "" {
		return WriteResult{}, missing("pass1-output")
	}
	for _, path := range []string{req.Input, req.Output} {
		if err := ValidateDistinctPaths(path, pass1, "pass1-output"); err != nil {
			return WriteResult{}, err
		}
	}
	if err := ValidateOutputFile(pass1, "pass1-output"); err != nil {
		return WriteResult{}, err
	}
	staged, err := stageOutput(pass1)
	if err != nil {
		return WriteResult{}, err
	}
	defer staged.cleanup()
	if err := staged.closeForQPDF(false); err != nil {
		return WriteResult{}, err
	}
	result, err := c.write(ctx, req, "--linearize", "--linearize-pass1="+fileArg(staged.file.Name()))
	if err != nil {
		return WriteResult{}, err
	}
	if err := staged.publish(ctx); err != nil {
		return WriteResult{}, err
	}
	result.Pass1Output = pass1
	return result, nil
}
