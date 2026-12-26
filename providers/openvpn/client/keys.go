package client

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/pem"
	"io"
	"os"
	"strings"

	"github.com/pascalandy/nicely/sdk/platform"
)

const (
	serverKeyName = "OpenVPN tls-crypt-v2 server key"
	clientKeyName = "OpenVPN tls-crypt-v2 client key"
	tokenKeyName  = "OpenVPN auth-token server key"

	staticKeyHead = "#\n# 2048 bit OpenVPN static key\n#\n-----BEGIN OpenVPN Static key V1-----\n"
	staticKeyFoot = "-----END OpenVPN Static key V1-----\n"

	staticKeySize = 256
	pemKeySize    = 128
	tagSize       = sha256.Size
	// serverKeyLimit bounds what the client reads of a server key file, which holds 269 bytes.
	serverKeyLimit = 64_000
	// MaxMetadata is the longest metadata that openvpn wraps, in bytes.
	MaxMetadata = 733
)

// Metadata is the text that a client key carries for the server. Without it, openvpn stores the time.
type Metadata struct {
	Text  string
	Given bool
}

func (m Metadata) check() error {
	if m.Given && (m.Text == "" || len(m.Text) > MaxMetadata) {
		return &UsageError{Field: "metadata", Value: m.Text}
	}
	return nil
}

func (m Metadata) args() []string {
	if !m.Given {
		return nil
	}
	return []string{base64.StdEncoding.EncodeToString([]byte(m.Text))}
}

// matches compares what a key carries with the request. The first byte is its type: 0 for text, 1 for the time.
func (m Metadata) matches(stored []byte) bool {
	if m.Given {
		return string(stored) == "\x00"+m.Text
	}
	return len(stored) == 9 && stored[0] == 1
}

func checkStaticKey(data []byte) error {
	body, headed := strings.CutPrefix(string(data), staticKeyHead)
	body, footed := strings.CutSuffix(body, staticKeyFoot)
	key, err := hex.DecodeString(strings.ReplaceAll(body, "\n", ""))
	if !headed || !footed || err != nil || len(key) != staticKeySize {
		return &RuntimeError{Reason: "malformed shared key"}
	}
	return nil
}

func checkPEMKey(name string) func([]byte) error {
	return func(data []byte) error {
		if key, ok := decode(data, name); !ok || len(key) != pemKeySize {
			return &RuntimeError{Reason: "malformed key"}
		}
		return nil
	}
}

// decode reads a file that holds one PEM block and nothing else, in the exact layout that openvpn writes.
// pem.Decode is looser than openvpn: it skips a broken block, and it takes blank lines and lines of any length.
// Only the line ends of Windows and white space after the block may differ.
func decode(data []byte, name string) ([]byte, bool) {
	block, _ := pem.Decode(data)
	if block == nil || block.Type != name || len(block.Headers) != 0 {
		return nil, false
	}
	text := bytes.TrimRight(bytes.ReplaceAll(data, []byte("\r\n"), []byte("\n")), " \t\r\n")
	if !bytes.Equal(text, bytes.TrimSpace(pem.EncodeToMemory(block))) {
		return nil, false
	}
	return block.Bytes, true
}

// checkClientKey unwraps the key as the server does, so a key that the server would reject never leaves the client.
// The layout is the one of tls_crypt_v2_wrap_client_key in src/openvpn/tls_crypt.c.
func checkClientKey(server []byte, metadata Metadata) func([]byte) error {
	return func(data []byte) error {
		malformed := &RuntimeError{Reason: "malformed client key"}
		body, ok := decode(data, clientKeyName)
		if !ok || len(body) < 2*staticKeySize+tagSize+2 {
			return malformed
		}
		key, wrapped := body[:staticKeySize], body[staticKeySize:]
		sealed, length := wrapped[:len(wrapped)-2], wrapped[len(wrapped)-2:]
		if int(binary.BigEndian.Uint16(length)) != len(wrapped) {
			return malformed
		}
		tag := sealed[:tagSize]
		block, err := aes.NewCipher(server[:32])
		if err != nil {
			return malformed
		}
		plain := make([]byte, len(sealed)-tagSize)
		cipher.NewCTR(block, tag[:aes.BlockSize]).XORKeyStream(plain, sealed[tagSize:])
		mac := hmac.New(sha256.New, server[64:96])
		mac.Write(length)
		mac.Write(plain)
		if !hmac.Equal(tag, mac.Sum(nil)) || !bytes.Equal(plain[:staticKeySize], key) || !metadata.matches(plain[staticKeySize:]) {
			return malformed
		}
		return nil
	}
}

// readServerKey refuses each file that is not exactly one server key. openvpn finds a short key only
// after it writes the client key. It also takes the first of two keys without a warning.
func readServerKey(path string) ([]byte, error) {
	if err := platform.CheckRegularInput(path); err != nil {
		return nil, inputError(path, err)
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, inputError(path, err)
	}
	data, err := io.ReadAll(io.LimitReader(f, serverKeyLimit+1))
	_ = f.Close()
	if err != nil {
		return nil, &RuntimeError{Reason: "the server key is unreadable"}
	}
	key, ok := decode(data, serverKeyName)
	if len(data) > serverKeyLimit || !ok || len(key) != pemKeySize {
		return nil, &FileError{Code: CodeInvalidServerKey, Path: path}
	}
	return key, nil
}
