package engine

import (
	"context"
	_ "embed"
	"fmt"
	"io"
	"maps"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/apple/pkl-go/pkl"

	"github.com/anttikotajarvi/bark/internal/barkerr"
	"github.com/anttikotajarvi/bark/internal/constants"
	"github.com/anttikotajarvi/bark/internal/stagefs"
)

// Embedded, since init runs before the core is downloaded.
//
//go:embed default_barkfile.pkl
var defaultBarkfile string

var dependenciesBlock = regexp.MustCompile(`(?m)^dependencies\s*(=\s*new\s*\w*\s*)?\{`)

// Init sets up dir as a data repo: PklProject if repo is set, the barkfile if bark is.
// It reports each file to out and never overwrites one; an existing PklProject only
// gains the bark dependency. If anything fails before resolving, nothing is written.
func Init(dir string, repo, bark bool, out io.Writer) error {

	/* Setup */
	const projectFile = "PklProject"
	ctx := context.Background()
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	staged := stagefs.New(root)
	var report []string // printed once the files are written
	needsResolve := false

	// ======================================================
	// PklProject
	// ======================================================
	if repo {
		entry := fmt.Sprintf(`["bark"] { uri = "%s" }`, constants.CorePackageURI)

		exists, err := staged.Exists(projectFile)
		if err != nil {
			return err
		}
		if !exists {
			text := "amends \"pkl:Project\"\n\ndependencies {\n  " + entry + "\n}\n"
			if err := staged.WriteNew(projectFile, text); err != nil {
				return err
			}
			report = append(report, "created  "+projectFile)
			needsResolve = true
		} else {
			old, err := staged.ReadFile(projectFile)
			if err != nil {
				return err
			}

			// Dependencies of a PklProject with this text, as alias -> URI.
			// A new evaluator each time: one caches the first text it sees.
			readDependencies := func(text string) (map[string]string, error) {
				ev, err := pkl.NewEvaluator(ctx, pkl.PreconfiguredOptions)
				if err != nil {
					return nil, err
				}
				defer ev.Close()
				mod := &pkl.ModuleSource{
					Uri:      &url.URL{Scheme: "file", Path: filepath.ToSlash(filepath.Join(dir, projectFile))},
					Contents: text,
				}
				var deps map[string]string
				err = ev.EvaluateExpression(ctx, mod,
					`dependencies.toMap().mapValues((_, d) -> if (d is RemoteDependency) d.uri else d.projectFileUri)`, &deps)
				return deps, err
			}

			before, err := readDependencies(old)
			if err != nil {
				return err
			}
			if _, ok := before["bark"]; ok {
				report = append(report, "skipped  "+projectFile+" (has bark)")
				// An earlier resolve may have failed.
				resolved, err := staged.Exists("PklProject.deps.json")
				if err != nil {
					return err
				}
				needsResolve = !resolved
			} else {
				// Insert as the first entry, or append a block if there is none.
				var text string
				if at := dependenciesBlock.FindStringIndex(old); at != nil {
					rest := old[at[1]:]
					if line, _, _ := strings.Cut(rest, "\n"); strings.TrimSpace(line) != "" {
						rest = strings.TrimLeft(rest, " \t") // a one-line block
						if !strings.HasPrefix(rest, "}") {
							rest = "  " + rest
						}
						rest = "\n" + rest
					}
					text = old[:at[1]] + "\n  " + entry + rest
				} else {
					text = strings.TrimRight(old, "\r\n") + "\n\ndependencies {\n  " + entry + "\n}\n"
				}

				// The edit is only a guess at the syntax, so let Pkl judge the result.
				want := maps.Clone(before)
				if want == nil {
					want = map[string]string{}
				}
				want["bark"] = constants.CorePackageURI
				after, err := readDependencies(text)
				if err != nil || !maps.Equal(after, want) {
					return barkerr.DependencyNotAdded(barkerr.DependencyNotAddedCtx{Path: projectFile, Entry: entry}).Because(err)
				}

				if err := staged.WriteFile(projectFile, text); err != nil {
					return err
				}
				report = append(report, "updated  "+projectFile+" (added bark)")
				needsResolve = true
			}
		}
	}

	// ======================================================
	// Barkfile
	// ======================================================
	if bark {
		exists, err := staged.Exists(constants.BarkfilePath)
		if err != nil {
			return err
		}
		if exists {
			report = append(report, "skipped  "+constants.BarkfilePath+" (exists)")
		} else {
			if err := staged.WriteNew(constants.BarkfilePath, defaultBarkfile); err != nil {
				return err
			}
			report = append(report, "created  "+constants.BarkfilePath)
		}
	}

	// ======================================================
	// Write
	// ======================================================
	if err := staged.Commit(); err != nil {
		return err
	}
	for _, line := range report {
		fmt.Fprintln(out, line)
	}

	// ======================================================
	// Resolve
	// ======================================================
	// `@bark/` imports fail until this has run. Needs the network.
	if needsResolve {
		msg, err := exec.CommandContext(ctx, "pkl", "project", "resolve", dir).CombinedOutput()
		if err != nil {
			return barkerr.ResolveFailed(barkerr.ResolveFailedCtx{Dir: dir, Output: strings.TrimSpace(string(msg))}).Because(err)
		}
		fmt.Fprintln(out, "resolved dependencies")
	}

	return nil
}
