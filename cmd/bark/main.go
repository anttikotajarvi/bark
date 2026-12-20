// Command bark drives the bark-core Pkl package through `pkl server`.
package main

import "os"

func main() {
	var f flags
	if err := new_BARK_cmd(&f).Execute(); err != nil {
		os.Exit(report(os.Stderr, err, f))
	}
}
