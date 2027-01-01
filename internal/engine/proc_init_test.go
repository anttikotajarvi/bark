package engine

import (
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/apple/pkl-go/pkl"

	"github.com/anttikotajarvi/bark/internal/barkerr"
	"github.com/anttikotajarvi/bark/internal/constants"
)

func TestCorePackageURI(t *testing.T) {
	if _, err := exec.LookPath("pkl"); err != nil {
		t.Skip("pkl not on PATH")
	}
	ctx := context.Background()
	ev, err := pkl.NewEvaluator(ctx, pkl.PreconfiguredOptions)
	if err != nil {
		t.Fatal(err)
	}
	defer ev.Close()
	core, err := filepath.Abs("../../core/PklProject")
	if err != nil {
		t.Fatal(err)
	}
	var uri string
	if err := ev.EvaluateExpression(ctx, pkl.FileSource(core), "package.uri", &uri); err != nil {
		t.Fatal(err)
	}
	if uri != constants.CorePackageURI {
		t.Errorf("core/PklProject is %s, but init writes %s", uri, constants.CorePackageURI)
	}
}

// The default barkfile must project on the repo's core.
func TestInitBarkfileProjects(t *testing.T) {
	ws := newRepo(t, "")
	if err := os.RemoveAll(filepath.Join(ws.Root, ".bark")); err != nil {
		t.Fatal(err)
	}
	if err := Init(ws.Root, true, true, io.Discard); err != nil {
		t.Fatal(err)
	}
	out, err := FullProject(ws)
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Result.Errors) > 0 || string(out.Projection) != "{}" {
		t.Errorf("got %s, errors %v", out.Projection, out.Result.Errors)
	}
}

func TestInitPklProject(t *testing.T) {
	if _, err := exec.LookPath("pkl"); err != nil {
		t.Skip("pkl not on PATH")
	}
	const (
		bark = `["bark"] { uri = "` + constants.CorePackageURI + `" }`
		toml = `["toml"] { uri = "package://pkg.pkl-lang.org/pkl-pantry/pkl.toml@1.0.0" }`
	)
	tests := map[string]struct {
		old, want string
		code      string // of the error; "" if the edit works
	}{
		"missing":   {"", "amends \"pkl:Project\"\n\ndependencies {\n  " + bark + "\n}\n", ""},
		"no block":  {"amends \"pkl:Project\"\n", "amends \"pkl:Project\"\n\ndependencies {\n  " + bark + "\n}\n", ""},
		"block":     {"amends \"pkl:Project\"\n// mine\ndependencies {\n  " + toml + "\n}\n", "amends \"pkl:Project\"\n// mine\ndependencies {\n  " + bark + "\n  " + toml + "\n}\n", ""},
		"one line":  {"amends \"pkl:Project\"\ndependencies { " + toml + " }\n", "amends \"pkl:Project\"\ndependencies {\n  " + bark + "\n  " + toml + " }\n", ""},
		"empty":     {"amends \"pkl:Project\"\ndependencies {}\n", "amends \"pkl:Project\"\ndependencies {\n  " + bark + "\n}\n", ""},
		"commented": {"amends \"pkl:Project\"\n/*\ndependencies {\n}\n*/\n", "", "DEPENDENCY_NOT_ADDED"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			file := filepath.Join(dir, "PklProject")
			if tt.old != "" {
				if err := os.WriteFile(file, []byte(tt.old), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			err := Init(dir, true, false, io.Discard)
			var be barkerr.BarkError
			code := ""
			if errors.As(err, &be) {
				code = be.Code()
			} else if err != nil {
				t.Fatal(err)
			}
			// Resolving needs the network and a published core; only the file matters here.
			if code == "RESOLVE_FAILED" {
				code = ""
			}
			if code != tt.code {
				t.Fatalf("got error %v, want code %q", err, tt.code)
			}
			want := tt.want
			if tt.code != "" {
				want = tt.old
			}
			got, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != want {
				t.Errorf("got:\n%s\nwant:\n%s", got, want)
			}
		})
	}
}
