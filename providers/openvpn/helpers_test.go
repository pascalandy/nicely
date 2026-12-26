package openvpn

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/pem"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
)

const (
	serverName = "OpenVPN tls-crypt-v2 server key"
	clientName = "OpenVPN tls-crypt-v2 client key"
	tokenName  = "OpenVPN auth-token server key"
)

func testPrinter(t *testing.T) *i18n.Printer {
	t.Helper()
	sub, err := fs.Sub(locales, "locales")
	if err != nil {
		t.Fatal(err)
	}
	bundle, err := i18n.Load(i18n.Locales(), sub)
	if err != nil {
		t.Fatal(err)
	}
	return bundle.Printer("en")
}

func registry(t *testing.T) contract.Registry {
	t.Helper()
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	return m.Registry()
}

// fake installs an openvpn that answers its version, writes its arguments in the returned file, then runs body.
// In body, $key is the output of --genkey.
func fake(t *testing.T, version, body string) string {
	t.Helper()
	bin := t.TempDir()
	seen := filepath.Join(bin, "seen")
	script := "#!/bin/sh\n[ \"$1\" = --version ] && { echo 'OpenVPN " + version + " x86_64-pc-linux-gnu'; exit 0; }\n" +
		"echo \"$*\" > '" + seen + "'\nkey=$3; [ \"$1\" = --tls-crypt-v2 ] && key=$5\n" + body + "\n"
	if err := os.WriteFile(filepath.Join(bin, "openvpn"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	return seen
}

func write(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "input")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// gives is a body that saves content as the new key.
func gives(t *testing.T, content string) string {
	t.Helper()
	return "/bin/cat '" + write(t, content) + "' > \"$key\""
}

// says is a body that prints content.
func says(t *testing.T, content string) string {
	t.Helper()
	return "/bin/cat '" + write(t, content) + "'"
}

// pattern gives bytes that no random key holds.
func pattern(size int) []byte {
	data := make([]byte, size)
	for i := range data {
		data[i] = byte(i)
	}
	return data
}

func pemKey(name string, data []byte) string {
	return string(pem.EncodeToMemory(&pem.Block{Type: name, Bytes: data}))
}

func staticKey(size int) string {
	var body strings.Builder
	for line := range slices.Chunk(pattern(size), 16) {
		body.WriteString(hex.EncodeToString(line) + "\n")
	}
	return "#\n# 2048 bit OpenVPN static key\n#\n-----BEGIN OpenVPN Static key V1-----\n" + body.String() + "-----END OpenVPN Static key V1-----\n"
}

// wrapKey wraps a client key as tls_crypt_v2_wrap_client_key of OpenVPN does.
func wrapKey(t *testing.T, server []byte, metadata string) []byte {
	t.Helper()
	key := pattern(256)
	plain := append(bytes.Clone(key), metadata...)
	length := binary.BigEndian.AppendUint16(nil, uint16(32+len(plain)+2))
	mac := hmac.New(sha256.New, server[64:96])
	mac.Write(length)
	mac.Write(plain)
	tag := mac.Sum(nil)
	block, err := aes.NewCipher(server[:32])
	if err != nil {
		t.Fatal(err)
	}
	cipher.NewCTR(block, tag[:16]).XORKeyStream(plain, plain)
	return bytes.Join([][]byte{key, tag, plain, length}, nil)
}

func run(t *testing.T, path string, args []string, flags map[string]string) contract.Outcome {
	t.Helper()
	call := provider.Call{Path: "openvpn " + path, Args: args, Flags: flags, JSON: true, Printer: testPrinter(t)}
	return Provider.Handlers[call.Path](t.Context(), call)
}
