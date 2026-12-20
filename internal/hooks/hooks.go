// Package hooks runs the barkfile's declared commands. Mirrors core/Hooks.pkl.
package hooks

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"

	"github.com/apple/pkl-go/pkl"
)

// Decl mirrors Hooks.pkl's Hook, without the hidden `command`.
type Decl struct {
	FingerprintDeps []string     `pkl:"fingerprintDeps"`
	Timeout         pkl.Duration `pkl:"timeout"`
}

// Command mirrors Hooks.pkl's Command.
type Command struct {
	Argv  []string          `pkl:"argv"`
	Env   map[string]string `pkl:"env"`
	Stdin *string           `pkl:"stdin"`
}

// inheritedEnv is passed through from bark's environment.
var inheritedEnv = []string{"PATH", "HOME"}

// Run runs cmd in dir under decl.Timeout and returns its stdout.
func Run(dir string, decl Decl, cmd Command) ([]byte, error) {
	timeout := decl.Timeout.GoDuration()
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	c := exec.CommandContext(ctx, cmd.Argv[0], cmd.Argv[1:]...)
	c.Dir = dir
	c.Stderr = os.Stderr
	if cmd.Stdin != nil {
		c.Stdin = strings.NewReader(*cmd.Stdin)
	}
	c.Env = os.Environ() // Not sure if env should be passed to hooks.
	for _, k := range inheritedEnv {
		if v, ok := os.LookupEnv(k); ok {
			c.Env = append(c.Env, k+"="+v)
		}
	}
	for k, v := range cmd.Env {
		c.Env = append(c.Env, k+"="+v)
	}

	out, err := c.Output()
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return nil, fmt.Errorf("timed out after %s", timeout)
	}
	return out, err
}
