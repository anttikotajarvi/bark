// A tiny demo of a file-system layer locked to the data repo root.
// Run from the bark-core directory:  go run ./cmd/fsdemo
package main

import (
	"fmt"
	"io/fs"
	"os"
)

func main() {
	// Open the data repo folder. Everything below happens inside it.
	root, err := os.OpenRoot("example")
	if err != nil {
		panic(err)
	}
	defer root.Close()
	repo := root.FS()

	// Ask about some paths, written relative to the repo root.
	paths := []string{
		"random-dir2/manual.pdf", // a file that exists
		"lots/L1",                // a folder that exists
		"lots/L9",                // doesn't exist
		"../go.mod",              // outside the repo: rejected
		"/etc/passwd",            // absolute path: rejected
		"./lots/L1",              // odd spelling: rejected
	}

	for _, p := range paths {
		info, err := fs.Stat(repo, p)
		if err != nil {
			fmt.Printf("%-24s  ERROR: %v\n", p, err)
		} else if info.IsDir() {
			fmt.Printf("%-24s  folder\n", p)
		} else {
			fmt.Printf("%-24s  file\n", p)
		}
	}
}
