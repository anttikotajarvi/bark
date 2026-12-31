package engine

import (
	"context"
	"errors"
	"io/fs"
	"maps"
	"slices"
	"strings"

	"github.com/anttikotajarvi/bark/internal/coretypes"
	"github.com/anttikotajarvi/bark/internal/session"
	"github.com/anttikotajarvi/bark/internal/workspace"
)

// ScriptNames lists the scripts the barkfile declares.
func ScriptNames(ws *workspace.Workspace) ([]string, error) {
	ctx := context.Background()
	s, err := session.Open(ctx, *ws)
	if err != nil {
		return nil, err
	}
	defer s.Close()
	return scriptNames(ctx, s)
}

// InitializerNames lists the initializers that create target; none if it is not in the graph.
func InitializerNames(ws *workspace.Workspace, target coretypes.QueryPath) ([]string, error) {
	ctx := context.Background()
	s, err := session.Open(ctx, *ws)
	if err != nil {
		return nil, err
	}
	defer s.Close()

	info, err := resolvePath(ctx, s, target)
	if err != nil || info == nil {
		return nil, err
	}
	return info.InitializerNames, nil
}

// ChildNodes lists the nodes directly under dir. Ones that can hold more end in "/".
func ChildNodes(ws *workspace.Workspace, dir coretypes.QueryPath) ([]string, error) {
	ctx := context.Background()
	s, err := session.Open(ctx, *ws)
	if err != nil {
		return nil, err
	}
	defer s.Close()

	graph := &session.Expr[coretypes.Node]{Src: "module.graph"}
	if err := s.EvalAll(ctx, s.BarkfileSrc(), graph); err != nil {
		return nil, err
	}

	node := graph.Val
	if dir != "." {
		for _, seg := range strings.Split(string(dir), "/") {
			if c, ok := node.(coretypes.CollectionNode); ok {
				node = c.Entry
			} else {
				node = fixedChildren(node)[seg] // nil if undeclared
			}
		}
	}

	var out []string
	add := func(name string, n coretypes.Node) {
		if holdsMore(n) {
			name += "/"
		}
		out = append(out, name)
	}

	// A collection's names are only on disk.
	if c, ok := node.(coretypes.CollectionNode); ok {
		entries, err := fs.ReadDir(s.Disk(), string(dir))
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
		for _, e := range entries {
			if e.IsDir() {
				add(e.Name(), c.Entry)
			}
		}
		return out, nil
	}

	children := fixedChildren(node)
	for _, name := range slices.Sorted(maps.Keys(children)) {
		add(name, children[name])
	}
	return out, nil
}

func fixedChildren(n coretypes.Node) map[string]coretypes.Node {
	switch n := n.(type) {
	case coretypes.DirNode:
		return n.Children
	case coretypes.IndexNode:
		return n.Children
	}
	return nil
}

func holdsMore(n coretypes.Node) bool {
	switch n.(type) {
	case coretypes.TableNode, coretypes.CollectionNode:
		return true
	}
	return len(fixedChildren(n)) > 0
}
