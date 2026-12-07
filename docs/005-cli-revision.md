# CLI Revision

Status: aspirational plan. Nothing here is implemented yet.

**The initializer design is deferred.** `004-initializer-design.md` and the current initializer scripts (`initializer-prepare`, `initializer-generate`) are subject to change until this revision is done. The scenarios and the analysis in sections 1 to 5 of that document still hold. The mechanics, especially the `prepare`/`generate` split, are expected to change once bark runs inside a single evaluator.

## 1. Decision

A native Go CLI becomes the only supported runner of bark. It drives Pkl through `pkl server`, the Pkl message passing API, using `pkl-go`.

- Plain `pkl` stays for authoring: editing data repo files, the LSP, `pkl eval` on a single entry, and unit tests of pure core functions.
- Running bark end-to-end with plain `pkl run` is no longer a goal. A hook already needed an orchestrator, and the pipeline already needed a shell script (`.dev/full-project`), so that goal was not met in practice.
- The `bark-core` Pkl package stays the single source of the core. The CLI is downstream of it.

## 2. Background: the message passing API

`pkl server` is a long-running Pkl process. The client talks to it over stdin and stdout with MessagePack messages of the form `[type, body]`.

- The client creates an evaluator (`0x20`), and declares the URI schemes it will answer, such as `bark:`.
- The client sends an evaluate request (`0x23`) with a `moduleUri`, optional `moduleText` and an optional `expr`. The response (`0x24`) carries the value of `expr` as data, not as rendered text.
- While evaluating, Pkl can ask the client for a resource (`0x26`) or a module (`0x28`). That happens when Pkl code does `read("bark:...")` or `import "bark:..."`. The evaluation pauses until the client answers.
- `trace()` output and warnings arrive as log messages (`0x25`).

`expr` is evaluated inside the module named by `moduleUri`, so it can call that module's functions directly. A short `moduleText` wrapper is only needed when one call needs several modules. One catch: `import(...)` inside `expr` cannot use a relative path, because the expression is evaluated as `repl:text`.

## 3. Target architecture

### Responsibilities

| Pkl core (the package) | Go CLI |
|---|---|
| Graph model, path resolution, entry tree | Starting `pkl server`, evaluators, request order |
| Schema and projection source generation | Writing generated and initialized files |
| Coherence checks, errors as data | Prompts, fingerprint approval |
| Initializer selection and generation | Running hooks |
| Types that data repo files import | Answering `bark-fs:` and `bark-hook:` reads |

All behaviour stays in Pkl. The CLI handles the process, I/O, prompts, hooks and sequencing.

### Data repo layout

```text
PklProject                 depends on bark-core, pins its version
.bark/bark.pkl             the barkfile, the only required file; the CLI evaluates against it
.bark/schemas/             schemas the graph refers to
.bark/output/              files the CLI writes for inspection and the LSP (gitignored)
```

`.bark/scripts/` is removed.

### Core API

`core/scripts/` (`pkl:Command` modules with `@Flag` options) is replaced by one library module of plain functions that take parameters and return data. A sketch:

```pkl
function renderSchema(barkfile: Barkfile): String
function preprocess(barkfile: Barkfile): PreprocessData
function renderProjection(barkfile: Barkfile, meta: PreprocessData): String
function postprocess(meta: PreprocessData, projection: Any): Result
function resolve(barkfile: Barkfile, path: String): PathInfo
function initialize(barkfile: Barkfile, path: String, name: String?): Mapping<String, FileOutput>
```

The names and signatures are placeholders. They are settled during the migration.

Functions must return data the CLI can decode. Function values cannot cross the protocol, so initializer objects with `generate` lambdas are not returned; their evaluated output is.

### Capabilities through `Barkfile`

The core never names a CLI-provided URI scheme. It calls functions declared on `Barkfile`, and the barkfile (`.bark/bark.pkl`) decides how to implement them.

- Filesystem: `isDir`, `listDir` and the existing existence predicate. Under the CLI they read `bark-fs:`. Under plain `pkl` they fall back to `read?` and globs, as today. This fixes the known limit that the Pkl-only adapter cannot tell files from directories.
- Hooks: `barkfile.hook(name)` (see section 4).

This is the pattern `readFile` and the `DirectoryShape` predicates already follow. It keeps pure core functions testable with `pkl:test` and a test `Barkfile`.

## 4. Hooks (proposal for the deferred initializer design)

A generator calls `barkfile.hook("fetch-product")`. Under the CLI, that is `read("bark-hook:fetch-product")`.

1. Pkl pauses and asks the CLI for the resource.
2. The CLI looks up the hook, checks fingerprint approval, runs the command and returns its stdout.
3. Evaluation continues with that output.

Properties:

- One evaluation instead of `prepare` then `generate`. The `--input` flag and the JSON handoff go away. `--input` is also capped at about 32K characters by the Windows command line.
- Hooks run only if a generator reaches the read, because Pkl is lazy. That gives scenario S5 without extra rules.
- A declined approval answers the read with an error. Evaluation fails and nothing is written (S10).
- Hooks are declared as data on `Barkfile`, next to `initializers`, for example `hooks { ["fetch-product"] { command = ...; fingerprintDeps = ... } }`. The URI only selects a declared hook by name, so Pkl code can never make the CLI run an arbitrary command.
- For S13 (listing without running user code), an initializer declares the hooks it uses as plain data, e.g. `uses = List("fetch-product")`.
- Hook arguments go in the URI (`bark-hook:fetch-product?path=products/P1`). That requires the hook command to be data, not a function of the barkfile as it is today.
- The evaluator must not have a short `timeoutSeconds`, since Pkl waits while the CLI prompts and runs the hook.
- To be verified: whether Pkl caches a resource read by URI within an evaluator, so that a hook read twice runs once.

## 5. What changes

| Today | Why it exists | After the revision |
|---|---|---|
| 7 stubs in `.bark/scripts/` | `pkl run` needs a file with `barkfile` bound | Removed. The CLI evaluates `expr` against `.bark/bark.pkl` |
| Stubs as a customization point | Intended for user overrides | Never worked: core script members are `local`. Customization goes through named `Barkfile` properties, added when a real need appears |
| `core/scripts/*.pkl` as `pkl:Command` | Command-line input and output | Library functions (section 3) |
| `projection-meta.pkl` rendered as Pkl source and re-evaluated | Passes data between processes | Removed. `preprocess(barkfile)` returns data directly, which also removes the error-constructor rendering workaround in `preprocess.pkl` |
| `ProjectionSchema.pkl`, `projection.pkl` | Pkl cannot create types at runtime | Kept. Core returns the source, the CLI writes it to `.bark/output/` |
| `write.pkl` and its `read*` directory workaround | Pkl writes files only through `output.files` | Removed. The CLI writes and copies files |
| `resolve.pkl`, `registry.pkl` rendering JSON | Output for a caller to parse | `expr` calls returning data |
| `init.pkl` reading `env:PWD` | Copying the template from Pkl | The CLI copies `core/template` |
| `prepare`/`generate` and `--input` | Passing hook output between processes | `barkfile.hook(name)` (section 4) |
| `.dev/full-project`, 6 `pkl` processes | Orchestration | About 2 requests in one evaluator: generate both sources and write them, then evaluate the projection and postprocess |
| `assumedOutputDir` must match the shell script | Generated imports resolve relative to it | Still exists, but the CLI owns the output directory and passes it in |

`003-conventions.md` lists **Command** as one of the three module kinds. That kind goes away with `core/scripts/`, and the conventions need updating when it does.

## 6. Versioning and distribution

- The `bark-core` package is the only source of the core. The CLI does not embed it. Embedding would hide the core from the LSP and plain `pkl`, so `@bark/...` imports in user files would break.
- The core exposes an API version constant. The CLI reads it first and refuses to run on a mismatch, with an error that names the version to upgrade to.
- `bark init` writes a `PklProject` pinned to a core version the CLI supports. The user's `PklProject` stays the single record of which core a repo uses.
- The CLI and the package are released together from one `v*` tag. `release.yml` gains a job that builds the CLI binaries.
- A Go test asserts that the CLI's supported core version equals `package.version` in `core/PklProject`, like the existing tag check in `release.yml`.

## 7. Repository layout

The core and the CLI live in this repository. Nobody installs bark by cloning it: the CLI binaries and the package are downloaded from a release.

```text
go.mod             at the root, so one vX.Y.Z tag serves the Go module and the package
cmd/bark/          main package
internal/          evaluator, readers, commands
core/              the Pkl package, unchanged in place
tests/             cases; the harness moves to Go
example/
```

`go.mod` sits at the root because a Go module in a subdirectory needs prefixed tags (`cli/v0.1.0`) for `go install`.

`pkl project package core` packages only `core/`, so Go code never reaches the published package.

## 8. Migration order

1. Extract each script's logic into library functions, and make the scripts thin wrappers that call them. `./.dev/test` stays green throughout, which shows behaviour did not change.
2. Write a minimal Go CLI that runs the pipeline by calling those functions. Keep it to a `project` command and a test harness. Port `tests/` to the Go harness and check it gives the same results as `./.dev/test`.
3. Remove the stubs, `projection-meta.pkl`, `write.pkl`, the command scripts and `.dev/full-project`.
4. Redo initializers on the new shape: an `initialize` function and `barkfile.hook(name)`. Revisit section 6 of `004-initializer-design.md` first.

Keep the CLI small until step 3 is done. If it grows `add`, `init` or completion before then, the initializer design ends up being made inside the CLI.

## 9. Risks

- **End-to-end tests need the CLI.** `pkl:test` cannot evaluate generated source text. Whole-pipeline tests move to Go. Pure functions stay testable with `pkl:test`.
- **Path containment.** When the CLI writes files from a returned mapping, paths that escape the data repo (`../../x`, absolute paths) must be rejected. Generators are user code. Keep the check in `Writer` or in the CLI, but keep it.
- **Protocol coupling.** The message passing protocol changes between Pkl versions. The CLI pins a Pkl version alongside the core version.
- **Caching across requests.** The evaluator caches loaded modules between requests. Whether evaluated values such as the resolved graph are also reused is unverified. Measure before relying on it.
