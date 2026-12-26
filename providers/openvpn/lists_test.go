package openvpn

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

// The texts below are cut from sources/openvpn-lists.txt and sources/openvpn-groups.txt. The last cipher and the last TLS cipher follow the C source.
const (
	cipherText = "The following ciphers and cipher modes are available for use\nkey mode only CBC mode is allowed.\n\n" +
		"AES-256-CBC  (256 bit key, 128 bit block)\nAES-256-GCM  (256 bit key, 128 bit block, TLS client/server mode only)\n" +
		"CHACHA20-POLY1305  (256 bit key, stream cipher, TLS client/server mode only)\n" +
		"\nThe following ciphers have a block size of less than 128 bits, \nand are therefore deprecated.  Do not use unless you have to.\n\n" +
		"DES-EDE-CBC  (128 bit key, 64 bit block)\nBIG-CFB  (1024 bit key, 64 bit block, TLS client/server mode only, disabled due to key size too large)\n\n"
	digestText = "The following message digests are available for use with\nSee also openssl list -digest-algorithms\n\n" +
		"SHA256 256 bit digest size\nSHA2-256/192 192 bit digest size\nSHAKE128 0 bit digest size\n\n"
	tlsText = "Available TLS Ciphers, listed in order of preference:\n\nFor TLS 1.3 and newer (--tls-ciphersuites):\n\nTLS_AES_256_GCM_SHA384\n" +
		"\nFor TLS 1.2 and older (--tls-cipher):\n\nTLS-ECDHE-RSA-WITH-AES-256-GCM-SHA384\nODD-SHA (No IANA name known to OpenVPN, use OpenSSL name.)\n" +
		"\nNote: Whether a cipher suite in this list can actually work depends\non the specific setup of both peers.\n\n"
	groupText = "Consider using 'openssl ecparam -list_curves' as alternative to running\nthis command.\n\nAvailable Elliptic curves/groups:\nsecp384r1\nprime256v1\n"
)

func TestLists(t *testing.T) {
	for _, tc := range []struct{ path, flag, body, data, text string }{
		{
			"cipher list", "--show-ciphers", cipherText,
			`{"ciphers":[{"block_bits":128,"deprecated":false,"disabled":false,"key_bits":256,"name":"AES-256-CBC","stream":false,"tls_only":false},` +
				`{"block_bits":128,"deprecated":false,"disabled":false,"key_bits":256,"name":"AES-256-GCM","stream":false,"tls_only":true},` +
				`{"block_bits":0,"deprecated":false,"disabled":false,"key_bits":256,"name":"CHACHA20-POLY1305","stream":true,"tls_only":true},` +
				`{"block_bits":64,"deprecated":true,"disabled":false,"key_bits":128,"name":"DES-EDE-CBC","stream":false,"tls_only":false},` +
				`{"block_bits":64,"deprecated":true,"disabled":true,"key_bits":1024,"name":"BIG-CFB","stream":false,"tls_only":true}],"count":5,"deprecated_count":2}`,
			"AES-256-CBC: 256-bit key, 128-bit block\nAES-256-GCM: 256-bit key, 128-bit block, TLS mode only\nCHACHA20-POLY1305: 256-bit key, stream cipher, TLS mode only\n" +
				"DES-EDE-CBC: 128-bit key, 64-bit block, deprecated\nBIG-CFB: 1024-bit key, 64-bit block, TLS mode only, deprecated, disabled on this machine\n",
		},
		{
			"digest list", "--show-digests", digestText,
			`{"count":3,"digests":[{"bits":256,"name":"SHA256"},{"bits":192,"name":"SHA2-256/192"},{"bits":0,"name":"SHAKE128"}]}`,
			"SHA256: 256 bits\nSHA2-256/192: 192 bits\nSHAKE128: 0 bits\n",
		},
		{
			"tls-cipher list", "--show-tls", tlsText,
			`{"tls12":[{"name":"TLS-ECDHE-RSA-WITH-AES-256-GCM-SHA384","openssl_name":false},{"name":"ODD-SHA","openssl_name":true}],"tls12_count":2,` +
				`"tls13":[{"name":"TLS_AES_256_GCM_SHA384","openssl_name":false}],"tls13_count":1}`,
			"TLS 1.3 and newer (--tls-ciphersuites):\nTLS_AES_256_GCM_SHA384\nTLS 1.2 and older (--tls-cipher):\nTLS-ECDHE-RSA-WITH-AES-256-GCM-SHA384\nODD-SHA\n",
		},
		{"group list", "--show-groups", groupText, `{"count":2,"groups":["secp384r1","prime256v1"]}`, "secp384r1\nprime256v1\n"},
	} {
		t.Run(tc.path, func(t *testing.T) {
			fake(t, "2.7.10", "[ \"$*\" = "+tc.flag+" ] || exit 9\n"+says(t, tc.body))
			got, err := json.Marshal(run(t, tc.path, nil, nil).Data)
			if err != nil || string(got) != tc.data {
				t.Fatalf("got %s %v", got, err)
			}
			var stdout bytes.Buffer
			path := "openvpn " + tc.path
			Provider.Handlers[path](t.Context(), provider.Call{Path: path, Stdout: &stdout, Printer: testPrinter(t)})
			if stdout.String() != tc.text {
				t.Fatalf("got %q", stdout.String())
			}
		})
	}
}

// TestWithoutTLS13 covers a crypto library that gives only the older list.
func TestWithoutTLS13(t *testing.T) {
	_, old, _ := strings.Cut(tlsText, "SHA384\n")
	fake(t, "2.7.10", says(t, "Available TLS Ciphers, listed in order of preference:\n"+old))
	data, ok := run(t, "tls-cipher list", nil, nil).Data.(fields)
	if !ok || data["tls13_count"] != 0 || data["tls12_count"] != 2 {
		t.Fatalf("%+v", data)
	}
}

// TestDrift proves that no list with an unknown or a cut line passes.
func TestDrift(t *testing.T) {
	want := contract.Verdict{Lead: contract.Runtime, Exit: contract.ExitRuntime}
	for _, tc := range []struct{ path, text, old, odd string }{
		{"cipher list", cipherText, "128 bit block)", "128 bits block)"},
		{"cipher list", cipherText, "The following ciphers have", "These ciphers have"},
		{"digest list", digestText, "SHA256 256 bit", "SHA256 256-bit"},
		{"tls-cipher list", tlsText, "TLS_AES_256_GCM_SHA384", "TLS_AES_256_GCM_SHA384 (new)"},
		{"tls-cipher list", tlsText, "For TLS 1.2 and older", "For TLS 1.2"},
		{"tls-cipher list", tlsText, "For TLS 1.3 and newer", "For TLS 1.3"},
		{"group list", groupText, "prime256v1", "prime256v1 (new)"},
		{"group list", groupText, "Available Elliptic", "Elliptic"},
	} {
		cut := tc.text[:len(tc.text)-len("\n")]
		if tc.path == "tls-cipher list" {
			cut, _, _ = strings.Cut(tc.text, "\nNote")
		}
		for _, body := range []string{strings.Replace(tc.text, tc.old, tc.odd, 1), cut, ""} {
			fake(t, "2.7.10", says(t, body))
			if v := registry(t).Decide(run(t, tc.path, nil, nil)); v != want {
				t.Fatalf("%s: got %+v for %q", tc.path, v, body)
			}
		}
	}
	for _, path := range []string{"cipher list", "digest list", "tls-cipher list", "group list"} {
		fake(t, "2.7.10", "echo 'Cannot get list'; exit 1")
		if v := registry(t).Decide(run(t, path, nil, nil)); v != want {
			t.Fatalf("%s: got %+v", path, v)
		}
	}
}
