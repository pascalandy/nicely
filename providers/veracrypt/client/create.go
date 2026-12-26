package client

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"unicode"
	"unicode/utf8"

	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"golang.org/x/sys/unix"
)

const (
	sectorSize = 512
	// MinSize is the smallest volume that VeraCrypt creates: 256 KiB of headers and 36 KiB of data.
	MinSize = 299_008
	// passwordLimit is the longest password of VeraCrypt, in bytes of UTF-8.
	passwordLimit = 128
	// keyfileSize is the size of each keyfile that VeraCrypt creates.
	keyfileSize = 128
	// poolSize is the size of the random pool of VeraCrypt, which reads no more of a random source.
	poolSize = 320
)

// Encryptions and Hashes are the names that VeraCrypt accepts. It ignores their case.
var (
	Encryptions = []string{
		"aes", "serpent", "twofish", "camellia", "kuznyechik", "aes-twofish", "aes-twofish-serpent",
		"camellia-kuznyechik", "camellia-serpent", "kuznyechik-aes", "kuznyechik-serpent-camellia",
		"kuznyechik-twofish", "serpent-aes", "serpent-twofish-aes", "twofish-serpent",
	}
	Hashes = []string{"sha-512", "sha-256", "blake2s-256", "whirlpool", "streebog", "argon2id"}
)

// Volume describes a new file volume without a file system.
type Volume struct {
	Path, PasswordFile, Size, Encryption, Hash string
	DryRun                                     bool
}

// ParseSize reads a number of bytes, or a number with K, M, G, or T, which are powers of 1024 as in VeraCrypt.
func ParseSize(text string) (int64, error) {
	digits := strings.TrimRight(text, "kKmMgGtTiIbB")
	unit, known := map[string]int64{
		"": 1, "k": 1 << 10, "m": 1 << 20, "g": 1 << 30, "t": 1 << 40, "kib": 1 << 10, "mib": 1 << 20, "gib": 1 << 30, "tib": 1 << 40,
	}[strings.ToLower(text[len(digits):])]
	n, err := strconv.ParseUint(digits, 10, 63)
	if !known || err != nil || int64(n) > (1<<63-1)/unit {
		return 0, &UsageError{"size", provider.Display(text) + " is not a size"}
	}
	size := int64(n) * unit
	if size < MinSize || size%sectorSize != 0 {
		return 0, &UsageError{"size", provider.Display(text) + " is too small or is not a multiple of 512 bytes"}
	}
	return size, nil
}

// CreateVolume writes a new encrypted volume, or only checks the request in a dry run. It gives the size of the volume.
func (c Client) CreateVolume(ctx context.Context, call provider.Call, v Volume) (int64, error) {
	size, err := ParseSize(v.Size)
	if err != nil {
		return 0, err
	}
	if !slices.Contains(Encryptions, v.Encryption) {
		return 0, &UsageError{"encryption", provider.Display(v.Encryption) + " is not an encryption algorithm"}
	}
	if !slices.Contains(Hashes, v.Hash) {
		return 0, &UsageError{"hash", provider.Display(v.Hash) + " is not a hash algorithm"}
	}
	path, err := c.ready(ctx, call)
	if err != nil {
		return 0, err
	}
	password, err := readPassword(v.PasswordFile)
	if err != nil {
		return 0, err
	}
	folder, err := checkOutput(v.Path)
	if err != nil {
		return 0, err
	}
	if err := checkSpace(folder, size); err != nil {
		return 0, outputError(v.Path, err)
	}
	if v.DryRun {
		return size, nil
	}
	return publish(v.Path, size, func(stage, random string) error {
		return c.feed(ctx, path, password, "--create", stage, "--size="+strconv.FormatInt(size, 10), "--volume-type=normal",
			"--encryption="+v.Encryption, "--hash="+v.Hash, "--filesystem=none", "--pim=0", "--keyfiles=", "--random-source="+random, "--stdin")
	})
}

// CreateKeyfile writes a new keyfile of random bytes, or only checks the request in a dry run. It gives the size of the file.
func (c Client) CreateKeyfile(ctx context.Context, call provider.Call, path string, dryRun bool) (int64, error) {
	if _, err := c.ready(ctx, call); err != nil {
		return 0, err
	}
	if _, err := checkOutput(path); err != nil || dryRun {
		return keyfileSize, err
	}
	return publish(path, keyfileSize, func(stage, random string) error {
		ended, err := c.run(ctx, call, path, "--create-keyfile", stage, "--random-source="+random)
		if err == nil && ended.Exit != 0 {
			err = mapFailure(ended.Exit, ended.Stderr)
		}
		return err
	})
}

// readPassword reads the one line of a password file. No error quotes it.
func readPassword(path string) (string, error) {
	err := platform.CheckRegularInput(path)
	var data []byte
	if err == nil {
		var f *os.File
		if f, err = os.Open(path); err == nil {
			data, err = io.ReadAll(io.LimitReader(f, passwordLimit+3))
			_ = f.Close()
		}
	}
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return "", &CodeError{CodeFileNotFound, path}
	case errors.Is(err, fs.ErrPermission):
		return "", &CodeError{CodePermissionDenied, path}
	case err != nil:
		return "", &UsageError{"password_file", provider.Display(path) + " is not a regular file"}
	}
	line := strings.TrimSuffix(strings.TrimSuffix(string(data), "\n"), "\r")
	if line == "" || len(line) > passwordLimit || !utf8.ValidString(line) || strings.ContainsFunc(line, unicode.IsControl) {
		return "", &CodeError{CodeInvalidPassword, path}
	}
	return line, nil
}

// checkOutput refuses an occupied path. A replaced volume or keyfile would lose its data for good, so no option allows it.
// It gives the real folder: VeraCrypt drops "link/.." as text, and the system follows the link first.
func checkOutput(path string) (string, error) {
	if err := (platform.FileOutput{Path: path}).Check(); err != nil {
		if _, exists := os.Lstat(path); exists == nil && errors.Is(err, fs.ErrInvalid) {
			err = fs.ErrExist
		}
		return "", outputError(path, err)
	}
	folder, err := realFolder(path)
	if err != nil {
		return "", outputError(path, err)
	}
	if !utf8.ValidString(folder) || !utf8.ValidString(path) {
		return "", &UsageError{"output", "the path is not UTF-8 text"}
	}
	return folder, nil
}

func realFolder(path string) (string, error) {
	folder, _ := filepath.Split(path)
	if folder == "" {
		folder = "."
	}
	folder, err := filepath.EvalSymlinks(folder)
	if err != nil {
		return "", err
	}
	return filepath.Abs(folder)
}

// checkSpace asks for twice the size, because the publication keeps a verified copy beside the file of VeraCrypt.
func checkSpace(folder string, size int64) error {
	var disk unix.Statfs_t
	if err := unix.Statfs(folder, &disk); err != nil {
		return err
	}
	if disk.Bavail*uint64(disk.Bsize)/2 < uint64(size) {
		return syscall.ENOSPC
	}
	return nil
}

// publish gives produce a private path and a file of random bytes. Only the user can read the result, as with VeraCrypt itself.
func publish(path string, size int64, produce func(stage, random string) error) (int64, error) {
	defer syscall.Umask(syscall.Umask(0o077))
	written, err := platform.FileOutput{Path: path}.Publish(func(stage string) error {
		folder, err := realFolder(stage)
		if err != nil {
			return err
		}
		seed := make([]byte, poolSize)
		_, _ = rand.Read(seed)
		random := filepath.Join(folder, "random")
		if err := os.WriteFile(random, seed, 0o600); err != nil {
			return err
		}
		if err := produce(filepath.Join(folder, filepath.Base(stage)), random); err != nil {
			return err
		}
		if info, err := os.Lstat(stage); err != nil || info.Size() == 0 {
			return &RuntimeError{"VeraCrypt wrote no file"}
		}
		return nil
	}, func(r io.Reader) error { return verify(r, size) })
	if err != nil {
		return 0, outputError(path, err)
	}
	return written, nil
}

// verify reads the whole file. Each part of a volume or keyfile looks random, so a block of zeros was never written.
func verify(r io.Reader, size int64) error {
	block, empty := make([]byte, sectorSize), make([]byte, sectorSize)
	var total int64
	for {
		n, err := io.ReadFull(r, block)
		total += int64(n)
		if n > 0 && bytes.Equal(block[:n], empty[:n]) {
			return &RuntimeError{"VeraCrypt left a part of the file empty"}
		}
		if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
			break
		}
		if err != nil {
			return err
		}
	}
	if total != size {
		return &RuntimeError{"VeraCrypt wrote a file of another size"}
	}
	return nil
}
