// Package access checks one distillation action before the caller performs it.
package access

import (
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

type Action string

const (
	Scratch           Action = "scratch"
	InstallDependency Action = "install-dependency"
	ReadProduction    Action = "read-production"
	WriteProduction   Action = "write-production"
	PaidCall          Action = "paid-call"
	InstallPermanent  Action = "install-permanent"
	Publish           Action = "publish"
	GrantKey          Action = "grant-key"
	Login             Action = "login"
	Sudo              Action = "sudo"
)

// Grants belong to one attempt. Each nonempty string authorizes only that exact target.
type Grants struct {
	Dependencies     bool   `json:"dependencies"`
	ProductionRead   string `json:"production_read"`
	PermanentInstall string `json:"permanent_install"`
	Publication      string `json:"publication"`
}

// Program identifies an absolute executable and its suggested installation step.
type Program struct {
	Path, Fix string
}

// Workspace is the attempt's owned root. Scratch targets and QA fixtures are relative to it.
type Request struct {
	Action           Action
	Target           string
	Workspace        *os.Root
	Programs         []Program
	Fixtures         []string
	VerifiedDelivery bool
}

type Block struct {
	Action      Action `json:"action"`
	Obstacle    string `json:"obstacle"`
	Actor       string `json:"actor"`
	Fix         string `json:"fix"`
	Requirement string `json:"requirement,omitempty"`
}

func (b *Block) Error() string {
	return string(b.Action) + " blocked by " + b.Obstacle + ". " + b.Actor + ": " + b.Fix
}

// Check returns the first obstacle without running an action or installing a prerequisite.
func (g Grants) Check(r Request) *Block {
	block := func(obstacle, actor, fix string) *Block {
		return &Block{Action: r.Action, Obstacle: obstacle, Actor: actor, Fix: fix}
	}
	switch r.Action {
	case Scratch, InstallDependency:
		if r.Action == InstallDependency && !g.Dependencies {
			return block("dependency-grant", "human", "Allow dependency installation or provide the program.")
		}
		if !ownedTarget(r.Workspace, r.Target) {
			return block("unowned-target", "agent", "Select a target inside this attempt's workspace.")
		}
	case ReadProduction:
		if strings.TrimSpace(r.Target) == "" || g.ProductionRead != r.Target {
			return block("read-grant", "human", "Approve this free read or supply a sandbox.")
		}
	case WriteProduction, PaidCall:
		return block("sandbox-required", "human", "Supply a sandbox for this action.")
	case InstallPermanent, Publish:
		if !r.VerifiedDelivery {
			return block("verification-required", "agent", "Complete verification before requesting delivery.")
		}
		approved := g.PermanentInstall
		if r.Action == Publish {
			approved = g.Publication
		}
		if strings.TrimSpace(r.Target) == "" || r.Target != approved {
			return block("delivery-grant", "human", "Approve this delivery action and destination.")
		}
	case GrantKey, Login, Sudo:
		return block("human-only", "human", "Complete the required access step yourself.")
	default:
		return block("unknown-action", "agent", "Specify a supported action.")
	}
	for _, p := range r.Programs {
		if filepath.IsAbs(p.Path) {
			if _, err := exec.LookPath(p.Path); err == nil {
				continue
			}
		}
		actor := "human"
		if g.Dependencies {
			actor = "agent"
		}
		fix := p.Fix
		if strings.TrimSpace(fix) == "" {
			fix = "Provide the executable in the attempt workspace."
		}
		b := block("missing-program", actor, fix)
		b.Requirement = p.Path
		return b
	}
	for _, name := range r.Fixtures {
		if readableFixture(r.Workspace, name) {
			continue
		}
		b := block("missing-fixture", "fixture-owner", "Supply the required QA data in this workspace.")
		b.Requirement = name
		return b
	}
	return nil
}

func readableFixture(root *os.Root, name string) bool {
	if root == nil || !fs.ValidPath(name) {
		return false
	}
	info, err := root.Stat(name)
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0o444 == 0 || info.Size() == 0 {
		return false
	}
	file, err := root.Open(name)
	return err == nil && file.Close() == nil
}

func ownedTarget(root *os.Root, target string) bool {
	if root == nil || !fs.ValidPath(target) {
		return false
	}
	info, err := root.Lstat(target)
	return errors.Is(err, fs.ErrNotExist) || (err == nil && info.Mode()&fs.ModeSymlink == 0)
}

// Run calls effect once after preflight. Use the same root for writes and recheck any redirected service target.
func (g Grants) Run(r Request, effect func() error) error {
	if b := g.Check(r); b != nil {
		return b
	}
	return effect()
}

// UnavailableDisplay selects a negative-test target only after a conclusive probe.
func UnavailableDisplay(candidates []string, available func(string) (bool, error)) (string, error) {
	for _, display := range candidates {
		if strings.TrimSpace(display) == "" {
			continue
		}
		used, err := available(display)
		if err != nil {
			return "", &Block{
				Action: Scratch, Obstacle: "display-probe-failed", Actor: "agent", Requirement: display,
				Fix: "Verify the disposable display before running the negative test.",
			}
		}
		if !used {
			return display, nil
		}
	}
	return "", &Block{
		Action: Scratch, Obstacle: "no-unavailable-display", Actor: "agent",
		Fix: "Supply another disposable display and verify that it is unavailable.",
	}
}
