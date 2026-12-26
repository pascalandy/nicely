package age

import (
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/providers/age/client"
	"github.com/pascalandy/nicely/sdk/contract"
)

// useReal runs a test against the installed age, with keys that it makes itself. The fake covers each code without it.
func useReal(t *testing.T, content string) {
	t.Helper()
	if os.Getenv("NCLY_DISTILL_LIVE") != "1" {
		t.Skip("set NCLY_DISTILL_LIVE=1 to run the installed age")
	}
	inFolder(t, map[string]string{"in": content, "p": "a passphrase\n", "wrong": "another\n", "demo": "AGE-PLUGIN-DEMO-1QQQQQQQQ3Q9TA8\n"})
	for _, line := range []string{
		"age-keygen -o pq", "age-keygen -pq=false -o classic", "age-keygen -pq=false -o other", "age-keygen -y -o pq.pub pq", "age-keygen -y -o classic.pub classic",
		"ssh-keygen -q -t ed25519 -C x -f ed -N ", "ssh-keygen -q -t rsa -b 2048 -C x -f rsa -N ", "ssh-keygen -q -t ecdsa -C x -f ec -N ", "ssh-keygen -q -t ed25519 -C x -f shut -N hunter22",
	} {
		words := strings.Split(line, " ")
		if out, err := exec.Command(words[0], words[1:]...).CombinedOutput(); err != nil {
			t.Fatalf("%s: %v %s", line, err, out)
		}
	}
}

func inline(t *testing.T, file string) string {
	return strings.ReplaceAll(strings.TrimSpace(read(t, file)), " ", ",")
}

func TestRealKeys(t *testing.T) {
	for _, content := range []string{"hello\n", strings.Repeat("x", 65536), strings.Repeat("y", 200000)} {
		useReal(t, content)
		for _, tc := range []struct {
			key, kind string
			safe      bool
		}{{"pq", "mlkem768x25519", true}, {"classic", "X25519", false}, {"ed", "ssh-ed25519", false}, {"rsa", "ssh-rsa", false}} {
			for i, source := range []string{"--recipient " + inline(t, tc.key+".pub"), "--recipients-file " + tc.key + ".pub", "--identity " + tc.key, "--armor --identity " + tc.key} {
				for _, dry := range []string{" --dry-run", ""} {
					done(t, "encrypt in out.age --force "+source+dry, map[string]any{"recipients": 1, "post_quantum": tc.safe, "armor": i == 3})
				}
				for _, dry := range []string{" --dry-run", ""} {
					done(t, "decrypt out.age back --force --identity other --identity "+tc.key+dry, map[string]any{"output_bytes": int64(len(content)), "post_quantum": tc.safe})
				}
				if got := run(t, "decrypt out.age back --dry-run --force --identity "+tc.key).Data.(map[string]any)["key_types"].([]string); len(got) != 1 || got[0] != tc.kind {
					t.Errorf("%s: %v", tc.key, got)
				}
				if read(t, "back") != content {
					t.Fatalf("%s: the content differs", source)
				}
				refusesTwice(t, "decrypt out.age no --identity other", client.CodeNoMatch)
			}
		}
	}
}

func TestRealPassphrase(t *testing.T) {
	useReal(t, "hello\n")
	for _, dry := range []string{" --dry-run", ""} {
		done(t, "passphrase encrypt in s.age --passphrase-file p"+dry, map[string]any{"work_factor": 18, "post_quantum": true})
		done(t, "passphrase encrypt in w.age --armor --work-factor 10 --passphrase-file p"+dry, map[string]any{"work_factor": 10, "armor": true})
	}
	for _, dry := range []string{" --dry-run", ""} {
		done(t, "passphrase decrypt s.age s --passphrase-file p"+dry, map[string]any{"work_factor": 18})
		done(t, "passphrase decrypt w.age w --passphrase-file p"+dry, map[string]any{"work_factor": 10})
	}
	if read(t, "s") != "hello\n" || read(t, "w") != "hello\n" {
		t.Fatal("the content differs")
	}
	refusesTwice(t, "passphrase decrypt s.age no --passphrase-file wrong", client.CodeWrongPassphrase)
	refusesTwice(t, "passphrase decrypt w.age no --passphrase-file p --max-work-factor 9", client.CodeWorkFactorTooHigh)
	refusesTwice(t, "decrypt s.age no --identity pq", client.CodePassphraseRequired)
	done(t, "encrypt in k.age --identity pq", nil)
	refusesTwice(t, "passphrase decrypt k.age no --passphrase-file p", client.CodeIdentityRequired)
	// The advice for a locked key file works.
	done(t, "passphrase encrypt pq pq.age --passphrase-file p --work-factor 10", nil)
	refusesTwice(t, "decrypt k.age no --identity pq.age", client.CodeIdentityLocked)
	refusesTwice(t, "encrypt in no --identity pq.age", client.CodeIdentityLocked)
	done(t, "passphrase decrypt pq.age open --passphrase-file p", nil)
	done(t, "decrypt k.age k --identity open", nil)
	absent(t, "no")
}

func TestRealRefusals(t *testing.T) {
	useReal(t, "hello\n")
	write(t, map[string]string{"mixed": read(t, "ec.pub") + read(t, "classic.pub"), "junk": "junk\n"})
	for _, dry := range []string{" --dry-run", ""} {
		done(t, "encrypt in mixed.age --recipients-file mixed"+dry, map[string]any{"recipients": 1, "skipped_recipients": 1})
	}
	for line, code := range map[string]contract.Code{
		"--recipients-file ec.pub":                               client.CodeInvalidRecipient,
		"--recipients-file junk":                                 client.CodeInvalidRecipient,
		"--recipients-file classic":                              client.CodeInvalidRecipient,
		"--recipient foo":                                        client.CodeInvalidRecipient,
		"--recipient age1bad":                                    client.CodeInvalidRecipient,
		"--recipient ssh-ed25519,AAAA":                           client.CodeInvalidRecipient,
		"--recipient github:foo":                                 client.CodeInvalidRecipient,
		"--recipients-file pq.pub --recipients-file classic.pub": client.CodeMixedRecipients,
		"--identity junk":                                        client.CodeInvalidIdentity,
		"--identity ec":                                          client.CodeInvalidIdentity,
		"--identity demo":                                        client.CodePluginMissing,
		"--recipient age1demo1qqqqqqqqdpasmr":                    client.CodePluginMissing,
	} {
		refusesTwice(t, "encrypt in no "+line, code)
	}
	for _, line := range []string{"ssh-keygen -q -t rsa -b 1024 -f small -N ", "ssh-keygen -q -t rsa -b 2048 -m PEM -f pem -N hunter22"} {
		words := strings.Split(line, " ")
		if out, err := exec.Command(words[0], words[1:]...).CombinedOutput(); err != nil {
			t.Fatalf("%s: %v %s", line, err, out)
		}
	}
	refusesTwice(t, "encrypt in no --recipients-file small.pub", client.CodeInvalidRecipient)
	if err := os.Rename("pem.pub", "moved"); err != nil {
		t.Fatal(err)
	}
	refusesTwice(t, "encrypt in no --identity pem", client.CodeInvalidIdentity)
	if err := os.Rename("moved", "pem.pub"); err != nil {
		t.Fatal(err)
	}
	// With its public key beside it, age gets as far as the password.
	done(t, "encrypt in pem.age --recipients-file pem.pub", nil)
	refusesTwice(t, "decrypt pem.age no --identity pem", client.CodeIdentityLocked)
	done(t, "encrypt in shut.age --recipients-file shut.pub", nil)
	refusesTwice(t, "decrypt shut.age no --identity shut", client.CodeIdentityLocked)
	refusesTwice(t, "decrypt shut.age no --identity junk", client.CodeInvalidIdentity)
	t.Setenv("AGE_PQC_REQUIRED", "YES")
	refusesTwice(t, "encrypt in no --identity classic", client.CodePostQuantumRequired)
	refusesTwice(t, "decrypt mixed.age no --identity classic", client.CodePostQuantumRequired)
	t.Setenv("AGE_PQC_REQUIRED", "ALLOW_ONLY_DECRYPT")
	refusesTwice(t, "encrypt in no --identity classic", client.CodePostQuantumRequired)
	done(t, "decrypt mixed.age allowed --identity classic", nil)
	t.Setenv("AGE_PQC_REQUIRED", "maybe")
	refusesTwice(t, "encrypt in no --identity classic", contract.UsageInvalid)
	absent(t, "no")
}

// TestRealDamage cuts and changes files at many places. Nothing is published then.
func TestRealDamage(t *testing.T) {
	useReal(t, strings.Repeat("some text\n", 14000))
	done(t, "encrypt in a --identity classic", nil)
	done(t, "encrypt in b --identity classic --armor", nil)
	done(t, "passphrase encrypt in c --passphrase-file p --work-factor 4", nil)
	for name, open := range map[string]string{"a": "decrypt bad no --identity classic", "b": "decrypt bad no --identity classic", "c": "passphrase decrypt bad no --passphrase-file p"} {
		whole := read(t, name)
		head := strings.Index(whole, "\n--- ") + 49
		cuts := []int{0, 5, 21, 40, 100, len(whole) / 2, len(whole) - 40, len(whole) - 1}
		if name != "b" {
			cuts = append(cuts, head, head+8, head+16, head+20, head+16+65552, head+16+2*65552)
		} else {
			cuts[len(cuts)-1] = len(whole) - 2 // age accepts a last line without its end.
		}
		for _, size := range cuts {
			write(t, map[string]string{"bad": whole[:size]})
			refusesTwice(t, open, client.CodeInvalidFile)
		}
		flipped := []byte(whole)
		flipped[len(flipped)-60] ^= 1
		for _, bad := range []string{whole + "x", string(flipped), "x" + whole} {
			write(t, map[string]string{"bad": bad})
			refusesTwice(t, open, client.CodeInvalidFile)
		}
	}
	write(t, map[string]string{"spaced": "\n  \n" + strings.ReplaceAll(read(t, "b"), "\n", "\r\n") + "\n \n"})
	done(t, "decrypt spaced fine --identity classic", nil)
	absent(t, "no")
}
