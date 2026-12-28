// Package stagefs is a directory whose changes wait in memory until Commit.
package stagefs

import (
	"errors"
	"io/fs"
	"os"
	"path"
	"slices"
	"strings"
	"syscall"
)

// FS reads as if its staged changes were applied. Paths are slash-separated and relative to root.
type FS struct {
	root    *os.Root
	changes []any // write, mkdir, remove or rename, oldest first
}

type (
	write struct {
		path, text string
		flag       int // os.O_EXCL or os.O_TRUNC
	}
	mkdir  struct{ path string }
	remove struct{ path string }
	rename struct{ from, to string }
)

func New(root *os.Root) *FS {
	return &FS{root: root}
}

// Exists reports whether p, a file or directory, exists.
func (f *FS) Exists(p string) (bool, error) {
	p, err := clean("stat", p)
	if err != nil {
		return false, err
	}
	n, err := f.find(p)
	return n.kind != missing, err
}

func (f *FS) ReadFile(p string) (string, error) {
	p, err := clean("read", p)
	if err != nil {
		return "", err
	}
	n, err := f.find(p)
	switch {
	case err != nil:
		return "", err
	case n.kind == missing:
		return "", pathErr("read", p, fs.ErrNotExist)
	case n.kind == dir:
		return "", pathErr("read", p, syscall.EISDIR)
	case n.disk == "":
		return n.text, nil
	}
	b, err := f.root.ReadFile(n.disk)
	return string(b), err
}

// WriteNew creates p and its parent directories; it fails if p exists.
func (f *FS) WriteNew(p, text string) error {
	p, n, err := f.target("create", p)
	if err != nil {
		return err
	}
	if n.kind != missing {
		return pathErr("create", p, fs.ErrExist)
	}
	f.changes = append(f.changes, write{p, text, os.O_EXCL})
	return nil
}

// WriteFile creates or overwrites p, and creates its parent directories.
func (f *FS) WriteFile(p, text string) error {
	p, n, err := f.target("write", p)
	if err != nil {
		return err
	}
	if n.kind == dir {
		return pathErr("write", p, syscall.EISDIR)
	}
	f.changes = append(f.changes, write{p, text, os.O_TRUNC})
	return nil
}

// MkdirAll creates directory p and its parents; an existing directory is fine.
func (f *FS) MkdirAll(p string) error {
	p, n, err := f.target("mkdir", p)
	if err != nil || n.kind == dir {
		return err
	}
	if n.kind == file {
		return pathErr("mkdir", p, syscall.ENOTDIR)
	}
	f.changes = append(f.changes, mkdir{p})
	return nil
}

// RemoveAll removes p and everything under it; a missing p is fine.
func (f *FS) RemoveAll(p string) error {
	p, n, err := f.target("remove", p)
	if err != nil || n.kind == missing {
		return err
	}
	f.changes = append(f.changes, remove{p})
	return nil
}

// Rename moves a file or directory and creates to's parent directories; it fails if to exists.
func (f *FS) Rename(from, to string) error {
	from, src, err := f.target("rename", from)
	if err != nil {
		return err
	}
	to, dst, err := f.target("rename", to)
	switch {
	case err != nil:
		return err
	case src.kind == missing:
		return pathErr("rename", from, fs.ErrNotExist)
	case dst.kind != missing:
		return pathErr("rename", to, fs.ErrExist)
	case within(from, to):
		return pathErr("rename", to, fs.ErrInvalid)
	}
	f.changes = append(f.changes, rename{from, to})
	return nil
}

// Commit applies the staged changes in order. It is not atomic: on error, the
// changes before the failed one are on disk and the rest stay staged.
func (f *FS) Commit() error {
	for len(f.changes) > 0 {
		if err := f.apply(f.changes[0]); err != nil {
			return err
		}
		f.changes = f.changes[1:]
	}
	return nil
}

func (f *FS) apply(change any) error {
	switch c := change.(type) {
	case write:
		if err := f.root.MkdirAll(path.Dir(c.path), 0o755); err != nil {
			return err
		}
		w, err := f.root.OpenFile(c.path, os.O_WRONLY|os.O_CREATE|c.flag, 0o644)
		if err != nil {
			return err
		}
		_, err = w.WriteString(c.text)
		return errors.Join(err, w.Close())
	case mkdir:
		return f.root.MkdirAll(c.path, 0o755)
	case remove:
		return f.root.RemoveAll(c.path)
	case rename:
		if err := f.root.MkdirAll(path.Dir(c.to), 0o755); err != nil {
			return err
		}
		return f.root.Rename(c.from, c.to)
	}
	panic("stagefs: unknown change")
}

type kind int

const (
	missing kind = iota
	file
	dir
)

// node is what a path holds.
type node struct {
	kind kind
	text string // a staged file's text
	disk string // where it is on disk now; empty if staged
}

// find returns what p, a clean path, holds: the newest change that decides it, else the disk.
func (f *FS) find(p string) (node, error) {
	for _, change := range slices.Backward(f.changes) {
		switch c := change.(type) {
		case write:
			switch {
			case p == c.path:
				return node{kind: file, text: c.text}, nil
			case within(p, c.path):
				return node{kind: dir}, nil
			case within(c.path, p):
				return node{}, nil
			}
		case mkdir:
			if within(p, c.path) {
				return node{kind: dir}, nil
			}
		case remove:
			if within(c.path, p) {
				return node{}, nil
			}
		case rename:
			switch {
			case within(c.to, p):
				p = c.from + strings.TrimPrefix(p, c.to) // keep looking under its old name
			case within(p, c.to):
				return node{kind: dir}, nil
			case within(c.from, p):
				return node{}, nil
			}
		}
	}

	info, err := f.root.Stat(p)
	switch {
	case errors.Is(err, fs.ErrNotExist), errors.Is(err, syscall.ENOTDIR): // ENOTDIR: a parent is a file
		return node{}, nil
	case err != nil:
		return node{}, err
	case info.IsDir():
		return node{kind: dir, disk: p}, nil
	}
	return node{kind: file, disk: p}, nil
}

// target cleans p and finds it, for a change to p. It fails on the root and under a file.
func (f *FS) target(op, p string) (string, node, error) {
	p, err := clean(op, p)
	if err != nil {
		return p, node{}, err
	}
	if p == "." {
		return p, node{}, pathErr(op, p, fs.ErrInvalid)
	}
	for parent := path.Dir(p); parent != "."; parent = path.Dir(parent) {
		n, err := f.find(parent)
		if err != nil {
			return p, node{}, err
		}
		if n.kind == file {
			return p, node{}, pathErr(op, p, syscall.ENOTDIR)
		}
	}
	n, err := f.find(p)
	return p, n, err
}

func clean(op, p string) (string, error) {
	c := path.Clean(p)
	if p == "" || !fs.ValidPath(c) {
		return p, pathErr(op, p, fs.ErrInvalid)
	}
	return c, nil
}

// within reports whether p is parent or under it.
func within(parent, p string) bool {
	return parent == "." || p == parent || strings.HasPrefix(p, parent+"/")
}

func pathErr(op, p string, err error) error {
	return &fs.PathError{Op: op, Path: p, Err: err}
}
