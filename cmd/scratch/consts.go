// Fixed names. Anything a user may change belongs in the barkfile.

package main

// barkfilePath is repo-relative, slash-separated as fs.FS wants it.
const barkfilePath = ".bark/bark.pkl"

// For parity
const (
	barkfileMarker = "barkfile"
	apiVersion     = 1 // the core API version this CLI supports
)
