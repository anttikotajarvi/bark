package stagefs

import (
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

// open returns an FS over a directory holding a.txt, dir/b.txt and dir/sub/c.txt.
func open(t *testing.T) (*FS, string) {
	t.Helper()
	tmp := t.TempDir()
	for p, text := range map[string]string{"a.txt": "a", "dir/b.txt": "b", "dir/sub/c.txt": "c"} {
		full := filepath.Join(tmp, p)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	root, err := os.OpenRoot(tmp)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { root.Close() })
	return New(root), tmp
}

// tree is every path on disk with its text; directories end in "/".
func tree(t *testing.T, root string) map[string]string {
	t.Helper()
	got := map[string]string{}
	fsys := os.DirFS(root)
	err := fs.WalkDir(fsys, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || p == "." {
			return err
		}
		if d.IsDir() {
			got[p+"/"] = ""
			return nil
		}
		b, err := fs.ReadFile(fsys, p)
		got[p] = string(b)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// Each case must read the same before and after Commit, and touch the disk only at Commit.
func TestChanges(t *testing.T) {
	tests := map[string]struct {
		do   func(f *FS) error
		want map[string]string
		gone []string
	}{
		"nothing": {
			do:   func(f *FS) error { return nil },
			want: map[string]string{"a.txt": "a", "dir/": "", "dir/b.txt": "b", "dir/sub/": "", "dir/sub/c.txt": "c"},
			gone: []string{"x", "a.txt/x", "di"},
		},
		"write new": {
			do: func(f *FS) error {
				return errors.Join(f.WriteNew("top.txt", "t"), f.WriteNew("new/./deep/x.txt", "x"))
			},
			want: map[string]string{"a.txt": "a", "dir/": "", "dir/b.txt": "b", "dir/sub/": "", "dir/sub/c.txt": "c",
				"top.txt": "t", "new/": "", "new/deep/": "", "new/deep/x.txt": "x"},
			gone: []string{"new/deep/x.txt/y", "new/dee"},
		},
		"overwrite": {
			do: func(f *FS) error {
				return errors.Join(f.WriteFile("a.txt", "long text"), f.WriteFile("a.txt", "2"), f.WriteFile("n.txt", "n"))
			},
			want: map[string]string{"a.txt": "2", "n.txt": "n", "dir/": "", "dir/b.txt": "b", "dir/sub/": "", "dir/sub/c.txt": "c"},
		},
		"mkdir": {
			do: func(f *FS) error { return errors.Join(f.MkdirAll("e/f"), f.MkdirAll("e/f"), f.MkdirAll("dir")) },
			want: map[string]string{"a.txt": "a", "dir/": "", "dir/b.txt": "b", "dir/sub/": "", "dir/sub/c.txt": "c",
				"e/": "", "e/f/": ""},
			gone: []string{"e/f/x"},
		},
		"remove, then recreate": {
			do: func(f *FS) error {
				return errors.Join(f.RemoveAll("dir"), f.RemoveAll("nope"), f.WriteNew("dir/b.txt", "new"))
			},
			want: map[string]string{"a.txt": "a", "dir/": "", "dir/b.txt": "new"},
			gone: []string{"dir/sub", "dir/sub/c.txt"},
		},
		"remove staged file keeps its directory": {
			do:   func(f *FS) error { return errors.Join(f.RemoveAll("dir"), f.WriteNew("n/x", ""), f.RemoveAll("n/x")) },
			want: map[string]string{"a.txt": "a", "n/": ""},
			gone: []string{"n/x", "dir"},
		},
		"file replaced by directory": {
			do: func(f *FS) error {
				return errors.Join(f.RemoveAll("a.txt"), f.RemoveAll("dir"), f.WriteNew("a.txt/x", "x"))
			},
			want: map[string]string{"a.txt/": "", "a.txt/x": "x"},
		},
		"rename directory with staged changes": {
			do: func(f *FS) error {
				return errors.Join(
					f.WriteNew("dir/n.txt", "n"), f.RemoveAll("dir/b.txt"),
					f.Rename("dir", "to/moved"),
					f.WriteFile("to/moved/sub/c.txt", "c2"), f.WriteNew("dir", "now a file"))
			},
			want: map[string]string{"a.txt": "a", "dir": "now a file", "to/": "", "to/moved/": "",
				"to/moved/n.txt": "n", "to/moved/sub/": "", "to/moved/sub/c.txt": "c2"},
			gone: []string{"dir/sub/c.txt", "to/moved/b.txt"},
		},
		"rename twice": {
			do:   func(f *FS) error { return errors.Join(f.RemoveAll("dir"), f.Rename("a.txt", "b"), f.Rename("b", "c")) },
			want: map[string]string{"c": "a"},
			gone: []string{"a.txt", "b"},
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			f, tmp := open(t)
			before := tree(t, tmp)
			if err := tt.do(f); err != nil {
				t.Fatal(err)
			}
			if got := tree(t, tmp); !maps.Equal(got, before) {
				t.Fatalf("disk changed before Commit: %v", got)
			}
			check := func(when string) {
				t.Helper()
				for p, text := range tt.want {
					if ok, err := f.Exists(filepath.Clean(p)); !ok || err != nil {
						t.Errorf("%s: Exists(%s) = %v, %v", when, p, ok, err)
					}
					if p[len(p)-1] == '/' {
						continue
					}
					if got, err := f.ReadFile(p); got != text || err != nil {
						t.Errorf("%s: ReadFile(%s) = %q, %v; want %q", when, p, got, err, text)
					}
				}
				for _, p := range tt.gone {
					if ok, err := f.Exists(p); ok || err != nil {
						t.Errorf("%s: Exists(%s) = %v, %v; want false", when, p, ok, err)
					}
				}
			}
			check("staged")
			if err := f.Commit(); err != nil {
				t.Fatal(err)
			}
			check("committed")
			if got := tree(t, tmp); !maps.Equal(got, tt.want) {
				t.Errorf("disk = %v\nwant %v", got, tt.want)
			}
		})
	}
}

func TestErrors(t *testing.T) {
	f, _ := open(t)
	if err := f.WriteNew("staged", ""); err != nil {
		t.Fatal(err)
	}
	read := func(p string) error { _, err := f.ReadFile(p); return err }
	tests := map[string]struct{ got, want error }{
		"new over disk":    {f.WriteNew("a.txt", ""), fs.ErrExist},
		"new over staged":  {f.WriteNew("staged", ""), fs.ErrExist},
		"new under file":   {f.WriteNew("a.txt/x/y", ""), syscall.ENOTDIR},
		"new under staged": {f.WriteNew("staged/x", ""), syscall.ENOTDIR},
		"write over dir":   {f.WriteFile("dir", ""), syscall.EISDIR},
		"mkdir over file":  {f.MkdirAll("a.txt"), syscall.ENOTDIR},
		"read missing":     {read("x"), fs.ErrNotExist},
		"read dir":         {read("dir"), syscall.EISDIR},
		"rename missing":   {f.Rename("x", "y"), fs.ErrNotExist},
		"rename over":      {f.Rename("a.txt", "staged"), fs.ErrExist},
		"rename into self": {f.Rename("dir", "dir/sub/x"), fs.ErrInvalid},
		"escape":           {f.WriteNew("../x", ""), fs.ErrInvalid},
		"absolute":         {f.WriteNew("/x", ""), fs.ErrInvalid},
		"empty":            {f.WriteNew("", ""), fs.ErrInvalid},
		"remove root":      {f.RemoveAll("."), fs.ErrInvalid},
	}
	for name, tt := range tests {
		if !errors.Is(tt.got, tt.want) {
			t.Errorf("%s: got %v, want %v", name, tt.got, tt.want)
		}
	}
	if len(f.changes) != 1 {
		t.Errorf("failed calls staged changes: %v", f.changes)
	}
}

func TestCommitFailure(t *testing.T) {
	f, tmp := open(t)
	if err := errors.Join(f.WriteNew("one", ""), f.WriteNew("two", "")); err != nil {
		t.Fatal(err)
	}
	// Someone else creates "two" after it was staged.
	if err := os.WriteFile(filepath.Join(tmp, "two"), []byte("theirs"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := f.Commit(); !errors.Is(err, fs.ErrExist) {
		t.Fatalf("got %v, want ErrExist", err)
	}
	if got := tree(t, tmp); got["two"] != "theirs" {
		t.Errorf("overwrote two: %v", got)
	}
	if len(f.changes) != 1 {
		t.Errorf("want only the failed change left, got %v", f.changes)
	}
}
