// Package graphmodel is the graph: the data repo layout declared in the
// barkfile with Meta.Dir, Meta.Table and so on. Mirrors core/sys/graphModel.pkl;
// pkl-go picks the struct for each node by its Pkl class name.
package graphmodel

import (
	"github.com/apple/pkl-go/pkl"
)

func init() {
	pkl.RegisterMappingFor[DirNode]("bark.sys.graphModel#DirNode")
	pkl.RegisterMappingFor[IndexNode]("bark.sys.graphModel#IndexNode")
	pkl.RegisterMappingFor[TableNode]("bark.sys.graphModel#TableNode")
	pkl.RegisterMappingFor[CollectionNode]("bark.sys.graphModel#CollectionNode")
}

// Node is one of DirNode, IndexNode, TableNode or CollectionNode.
type Node interface{ node() }

// DirNode is a directory with named children.
type DirNode struct {
	Children map[string]Node `pkl:"_nodes"`
}

// IndexNode is a directory whose index.pkl conforms to Schema. Its children
// are required on disk but hidden from the projection.
type IndexNode struct {
	Schema   Schema          `pkl:"_schema"`
	Children map[string]Node `pkl:"_nodes"`
}

// TableNode is a directory of .pkl files, each conforming to Schema.
type TableNode struct {
	Schema Schema `pkl:"_schema"`
}

// CollectionNode is a directory of arbitrarily named subdirectories, each
// shaped like Entry.
type CollectionNode struct {
	Entry Node `pkl:"_entryNode"`
}

// Schema is a schema module the graph refers to.
type Schema struct {
	URI string `pkl:"uri"` // absolute; identifies the schema
}

func (DirNode) node()        {}
func (IndexNode) node()      {}
func (TableNode) node()      {}
func (CollectionNode) node() {}
