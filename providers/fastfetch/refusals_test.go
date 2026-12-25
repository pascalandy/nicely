package fastfetch

import (
	"context"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/providers/fastfetch/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestProviderCheck(t *testing.T) {
	if err := provider.Check(Provider); err != nil {
		t.Fatal(err)
	}
}

func TestMissingProgram(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	dir := t.TempDir()
	config := write(t, filepath.Join(dir, "c.jsonc"), `{"modules":["command"]}`)
	want := contract.Verdict{Lead: contract.PrereqMissing, Exit: contract.ExitHuman}
	for path := range Provider.Handlers {
		c := provider.Call{Path: path, Flags: map[string]string{}}
		switch path {
		case "fastfetch run":
			c.Flags["config"] = config
		case "fastfetch config create":
			c.Args = []string{filepath.Join(dir, "new")}
		}
		refuses(t, c, want, dir)
	}
}

type refusal struct {
	name, script string
	call         provider.Call
	want         contract.Verdict
}

// refuses checks both modes of a command with a dry run, and the only mode of the others.
func refuses(t *testing.T, c provider.Call, want contract.Verdict, dir string) {
	t.Helper()
	c.Printer = testPrinter(t)
	if c.Path == "fastfetch run" || c.Path == "fastfetch config create" {
		providertest.Refuses(t, Provider, c, want, dir)
		return
	}
	c.JSON = true
	if got := registry(t).Decide(run(c)); got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func refuse(t *testing.T, dir string, cases []refusal) {
	t.Helper()
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fake(t, tc.script)
			refuses(t, tc.call, tc.want, dir)
		})
	}
}

// unused ends a run that no refusal may reach.
const unused = "echo reached; exit 9"

func TestSourceRefusals(t *testing.T) {
	dir := t.TempDir()
	config := func(name, text string) []string {
		return []string{"config", write(t, filepath.Join(dir, name), text)}
	}
	pipe := filepath.Join(t.TempDir(), "pipe")
	if err := syscall.Mkfifo(pipe, 0o600); err != nil {
		t.Fatal(err)
	}
	network, invalid := usage(client.CodeNetworkBlocked), usage(client.CodeConfigInvalid)
	show := func(flags ...string) provider.Call { return call("show", nil, flags...) }
	program := config("program", `{"modules":[{"type":"COMMAND","text":"x"}]}`)
	refuse(t, dir, []refusal{
		{"unknown module", unused, call("show", []string{"os", "nope"}), usage(client.CodeModuleInvalid)},
		{"module that runs programs", unused, call("render", []string{"command"}), usage(client.CodeModuleInvalid)},
		{"drawing as a fact", unused, call("show", []string{"Colors"}), usage(client.CodeModuleInvalid)},
		{"module with a separator", unused, call("show", []string{"os:command"}), usage(client.CodeModuleInvalid)},
		{"network module", unused, call("watch", []string{"weather"}), network},
		{"network module in a config", unused, show(config("net", `{"modules":[{"type":"PublicIP"}]}`)...), network},
		{"network name in a config", unused, call("run", nil, config("net2", `{"modules":["weather","command"]}`)...), network},
		{"program in a config", unused, show(program...), usage(client.CodeProgramBlocked)},
		{"program in a watch", unused, call("watch", nil, program...), usage(client.CodeProgramBlocked)},
		{"program as a logo", unused, call("render", nil, config("logo", `{"logo":{"source":"x","type":"command-raw"}}`)...), usage(client.CodeProgramBlocked)},
		{"escaped program", unused, show(config("esc", `{"modules":[{"type":"\u0063ommand"}]}`)...), usage(client.CodeProgramBlocked)},
		{"NUL after a type", unused, show(config("nul", `{"modules":[{"type":"command\u0000"}]}`)...), invalid},
		{"equal keys", unused, show(config("dup", `{"modules":[{"type":"os","type":"command"}]}`)...), invalid},
		{"broken config", unused, show(config("bad", `{"modules":["os"`)...), invalid},
		{"open comment", unused, show(config("open", `{} /* `)...), invalid},
		{"two objects", unused, show(config("two", `{} {}`)...), invalid},
		{"list as a config", unused, show(config("list", `["os"]`)...), invalid},
		{"text that is not UTF-8", unused, show(config("utf", "{\"a\":\"\xff\"}")...), invalid},
		{"missing config", unused, show("config", filepath.Join(dir, "nope")), usage(client.CodePathNotFound)},
		{"missing parent then dots", unused, show("config", filepath.Join(dir, "nope")+"/../bad"), usage(client.CodePathNotFound)},
		{"config in a pipe", unused, show("config", pipe), usage(contract.UsageInvalid)},
		{"empty config name", unused, show("config", ""), usage(contract.UsageInvalid)},
		{"unknown preset", unused, show("preset", "nope"), usage(contract.UsageInvalid)},
		{"listed preset without a file", "", show("preset", "lost"), usage(contract.UsageInvalid)},
		{"modules and a config", unused, call("show", []string{"os"}, program...), usage(contract.UsageInvalid)},
		{"run without a config", unused, call("run", nil), usage(contract.UsageInvalid)},
		{"run without a program", unused, call("run", nil, config("quiet", `{"modules":["os"]}`)...), usage(contract.UsageInvalid)},
		{"range of frames", unused, call("watch", nil, "frames", "0"), usage(contract.UsageInvalid)},
		{"range of interval", unused, call("watch", nil, "interval", "49"), usage(contract.UsageInvalid)},
		{"watch over ten minutes", unused, call("watch", nil, "interval", "60000", "frames", "11"), usage(contract.UsageInvalid)},
	})
}

func TestUnreadableConfig(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root reads every file")
	}
	dir := t.TempDir()
	closed := write(t, filepath.Join(dir, "closed"), "{}")
	if err := os.Chmod(closed, 0); err != nil {
		t.Fatal(err)
	}
	fake(t, unused)
	refuses(t, call("show", nil, "config", closed), usage(client.CodePermissionDenied), dir)
}

func TestAnswersThatFail(t *testing.T) {
	dir := t.TempDir()
	quiet := write(t, filepath.Join(dir, "quiet"), `{}`)
	osOnly := call("show", []string{"os"})
	runtime := failed(contract.Runtime)
	refuse(t, dir, []refusal{
		{"nothing detected", says(`[{"type":"OS","error":"none"}]`), osOnly, failed(client.CodeNothingDetected)},
		{"config of the wrong shape", says(`{"error":"Property 'modules'"}`), call("show", nil, "config", quiet), usage(client.CodeConfigInvalid)},
		{"config with an unknown key", "echo 'JsonConfig Error (display.x): Unknown' >&2; exit 221", call("show", nil, "config", quiet), usage(client.CodeConfigInvalid)},
		{"unknown failure", "echo boom >&2; exit 1", osOnly, runtime},
		{"no JSON", "echo boom", osOnly, runtime},
		{"truncated JSON", `echo '[{"type":"OS","result":1'`, osOnly, runtime},
		{"another module", says(`[{"type":"CPU","result":1}]`), osOnly, runtime},
		{"no result and no error", says(`[{"type":"OS"}]`), osOnly, runtime},
		{"missing timing", says(`[{"type":"OS","result":1}]`), call("show", []string{"os"}, "timings", "true"), runtime},
		{"watch that ends", "echo once", call("watch", []string{"os"}, "frames", "2"), runtime},
		{"watch without frames", `printf 'x\033[J'; exec /bin/sleep 5`, call("watch", []string{"os"}, "frames", "1"), runtime},
	})
}

func TestCancellation(t *testing.T) {
	image := write(t, filepath.Join(t.TempDir(), "i.png"), png)
	marker := filepath.Join(t.TempDir(), "started")
	for _, signal := range []struct {
		signal syscall.Signal
		want   contract.Verdict
	}{
		{syscall.SIGINT, contract.Verdict{Lead: contract.Interrupted, Exit: contract.ExitInterrupted}},
		{syscall.SIGTERM, contract.Verdict{Lead: contract.Terminated, Exit: contract.ExitTerminated}},
	} {
		for name, c := range map[string]provider.Call{
			"show":  call("show", []string{"os"}),
			"watch": call("watch", []string{"os"}, "logo", "arch"),
			"image": call("render", []string{"os"}, "logo", image, "logo-type", "sixel"),
		} {
			t.Run(name+" "+signal.signal.String(), func(t *testing.T) {
				_ = os.Remove(marker)
				fake(t, `: > "`+marker+`"
exec /bin/sleep 10
`)
				c.JSON, c.Printer = true, testPrinter(t)
				providertest.Cancels(t, registry(t), providertest.CancelCase{Marker: marker, Signal: signal.signal, Want: signal.want}, func(ctx context.Context) contract.Outcome {
					return Provider.Handlers[c.Path](ctx, c)
				})
			})
		}
	}
}
