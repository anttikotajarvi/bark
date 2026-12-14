package main

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"strings"

	"github.com/apple/pkl-go/pkl"
)

// hookDecl mirrors core/Hooks.pkl's Hook, without the hidden `command`.
type hookDecl struct {
	FingerprintDeps []string     `pkl:"fingerprintDeps"`
	Timeout         pkl.Duration `pkl:"timeout"`
}

// hookCommand mirrors core/Hooks.pkl's Command.
type hookCommand struct {
	Argv  []string          `pkl:"argv"`
	Env   map[string]string `pkl:"env"`
	Stdin *string           `pkl:"stdin"`
}

// barkHook answers bark-hook: reads; decls is set by loadBarkfile.
type barkHook struct {
	dir   string // data repo root
	decls map[string]hookDecl
	build func(name, args string) (hookCommand, error)
}

func (*barkHook) Scheme() string                                  { return "bark-hook" }
func (*barkHook) IsGlobbable() bool                               { return false }
func (*barkHook) HasHierarchicalUris() bool                       { return false }
func (*barkHook) ListElements(url.URL) ([]pkl.PathElement, error) { return nil, nil }

func (r *barkHook) Read(u url.URL) ([]byte, error) {
	decl, ok := r.decls[u.Opaque]
	if !ok {
		return nil, fmt.Errorf("bark-hook:%s: no such hook in the barkfile's hooks", u.Opaque)
	}
	// RawQuery, not Query(): form decoding turns base64 '+' into ' '.
	if _, err := base64.StdEncoding.DecodeString(u.RawQuery); err != nil {
		return nil, fmt.Errorf("bark-hook:%s: args are not base64: %w", u.Opaque, err)
	}
	cmd, err := r.build(u.Opaque, u.RawQuery)
	if err != nil {
		return nil, fmt.Errorf("bark-hook:%s: building the command: %w", u.Opaque, err)
	}
	// Not approved yet: any declared hook runs.
	out, err := runHook(r.dir, decl, cmd)
	if err != nil {
		return nil, fmt.Errorf("bark-hook:%s: %s: %w", u.Opaque, strings.Join(cmd.Argv, " "), err)
	}
	return out, nil
}

// inheritedEnv is passed through from bark's environment.
var inheritedEnv = []string{"PATH", "HOME"}

// runHook runs cmd in dir under decl.Timeout and returns its stdout.
func runHook(dir string, decl hookDecl, cmd hookCommand) ([]byte, error) {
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
