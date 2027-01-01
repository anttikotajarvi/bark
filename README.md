# Bark implementation notes (temporary)

This is a working decision log, not polished user documentation. It records the small semantic choices and emergent behavior discovered while building the current projection pipeline.

## Repository layout

```text
cmd/bark/    the CLI
internal/    the Go packages behind it
core/        the bark package, consumed as `@bark/...`; its own PklProject
docs/        design docs
example/     a data repo that depends on ../core; the playground
tests/       cases for the old Pkl-only pipeline, not ported to the CLI yet
.github/     release workflow
```

The core is a Pkl package, and `example/` uses its source as a local project dependency (`["bark"] = import("../core/PklProject")`). Everything inside the core refers to its own files with relative imports, which resolve inside the package.

## Data repo layout

```text
PklProject                 depends on bark
.bark/bark.pkl             the barkfile, the only file bark requires
.bark/schemas/             schemas the graph refers to (imported by the barkfile)
```

The barkfile (`.bark/bark.pkl`) defines everything bark needs, in place or by importing other files. The graph takes schemas as imported modules (`import "schemas/Product.pkl"`, then `new Meta.Table { schema = Product }`); imports resolve relative to the file that writes them.

## Barkfile and config

`Barkfile` (`core/Barkfile.pkl`) is everything bark needs from a data repo. The barkfile, `.bark/bark.pkl`, amends it.

- `imports` holds the Pkl files bark may see, usually `import*("../**.pkl")`. The glob lives in the barkfile because globs and `read` resolve relative to the file that contains them. `without(imports, dirs)` drops directories. Bark uses `files`: `imports` keyed by repo-relative path, without `config.omittedFilenames`. Values stay lazy.
- `config` (`Config.pkl`) holds settings with defaults, overridden in a `config { ... }` block:
  - `coreRoot` is the prefix generated source uses for core modules. It defaults to where the core was loaded from (pinning the exact version); `example/` sets `@bark/`. An override that does not resolve only fails when a generated module is evaluated.
  - `omittedFilenames` lists file names left out of the projection.

## Packaging and release

`core/PklProject` is the package definition. A `v*` tag runs `.github/workflows/release.yml`, which checks that the tag matches `package.version`, runs `pkl project package core`, builds the CLI, and publishes the zip, metadata and binaries as release assets. `baseUri` is built so that `package://github.com/...` resolves to those asset URLs.

## Failure policy

The guiding rule is: generate Pkl whenever the observed state can be represented, then let Pkl validate its meaning. Generated source may therefore be syntactically valid while deliberately failing the generated schema.

Failures fall into three categories:

- **Deferred Pkl validation.** Missing indexes, wrong collection entry types, invalid imported values, and schema mismatches are represented in the generated projection and rejected when it is evaluated against the generated types.
- **Bark validation errors.** Missing required directories, manifest sidecar mismatches, missing manifest targets, duplicate manifest ids and name clashes are collected under `metadata.problems`. The barkfile's `checks` decide which of them become `result.errors`, and can add their own, without throwing a Pkl error.
- **Natural Pkl failures.** Malformed Pkl, invalid imports or amendments, and schema evaluation failures fail at their normal evaluation point with the complete Pkl diagnostic.

The output has three top-level values: `projection`, `metadata`, and `result`. An empty `result.errors` is the canonical successful result. When errors are present, `bark project` still prints the output, but exits with an error.

An unresolved `IndexNode` demonstrates the deferred approach. Its seeded mapping is rendered as:

```pkl
new Dynamic {}
```

This is an intentional placeholder: it keeps the generated Pkl valid as source while guaranteeing that evaluation fails against the indexed schema type.

Directory-shape detection is deliberately hoisted. Seeding alone cannot preserve whether a path existed: a missing `products/` and an existing empty `products/` would both become `{}`. Mapping defaults can then make both appear valid. Static children below an index boundary also disappear from projection and cannot be checked by the generated schema. Filesystem existence is therefore checked before those paths are seeded, while the resulting validation errors are carried in metadata for postprocess.

In this context, an **invalid directory shape** means a missing graph-required filesystem path, including static descendants beneath observed collection entries. It does not mean an empty index, a wrong entry type, or another state that can be represented and deferred to Pkl validation.

## Graph semantics

- The graph is additive. It declares the minimum structure known to exist in the projection; it does not describe everything that is allowed to exist.
- Statically declared paths must exist as directories in the filesystem.
- A declared directory may be empty and must still appear in the projection.
- A missing declared directory is recorded as a problem before projection code is generated.
- Schema stubs such as `schema.pkl` are not used as evidence that a directory exists. Directory checks operate on the directory path itself.
- `DirNode` declares named child properties.
- `TableNode` projects ordinary files as mapping elements keyed by filename stem.
- `CollectionNode` projects child directories as mapping elements keyed by directory name.
- `IndexNode` projects the directory's `index.pkl`; its declared children are still required filesystem paths, but are not projected automatically.
- Collection entry names are dynamic, but every observed collection child is seeded and checked against the collection's entry-node shape.

Example: if `products/` exists but has no product entries, the generated projection still contains:

```pkl
`products` {}
```

If `products/` itself is missing, `result.errors` contains a `MISSING_REQUIRED_DIRECTORIES` error.

## Loose structure

- Classes generated for `DirNode` values are `open class` declarations.
- Declared members remain typed while the design leaves room for additional structure.
- Undeclared structural directories are rendered as `Dynamic` objects.
- Undeclared empty directories outside graph collection boundaries cannot currently be discovered or projected; static paths and observed collection children are seeded.

## Entry-tree behavior

- Statically declared paths and observed collection children are both seeded, including empty directories.
- `index.pkl` is a filesystem-level projection boundary, independent of whether the graph declares an `IndexNode`.
- A file named like the directory beside it (`foo.pkl` and `foo/`) is left out of the projection and reported as a `NAME_CLASH` problem.
- Files named in `config.omittedFilenames` (by default `schema.pkl` and `index-schema.pkl`) are left out of projected entries, in any directory.
- Which files bark can see at all is decided in the barkfile (see Barkfile and config).

## Projection code generation

- The graph does not control entry-tree insertion or index collapse.
- During rendering, it is consulted to choose syntax:
  - `DirNode` and loose directory children become properties.
  - `TableNode` and `CollectionNode` children become mapping elements.
- Indexed entries render as direct imports.
- A seeded `IndexNode` without `index.pkl` renders as `new Dynamic {}` so normal Pkl type validation rejects it.
- Declared object properties are amended with readable nested blocks.
- Generated source intentionally favors readable Pkl over compact output.

## Pkl behavior that affected the design

- Mapping-typed properties can default to empty mappings. Schema evaluation alone therefore cannot distinguish an omitted directory from an existing empty directory.
- That is why filesystem shape validation and tree seeding happen before rendering.
- Empty collection entries are interpreted by their entry-node type: an empty table may be valid, while an empty index fails validation.
- `open class` permits extension through subclasses; it does not make arbitrary properties valid on a base-class object literal by itself.
- `import*` loads every matched module. A module whose type annotations import something unresolvable fails to load, and that fails the whole glob; an ordinary failing value (`x = throw(...)`) stays lazy. A stray unloadable Pkl file in a data repo therefore breaks every stage.
- A module that amends another cannot declare a typed property.
- A property holding a function has to be called with `.apply(...)`.
- An `import()` expression is lazy.
- Pkl caches packages by URI. Changing a published version's contents without bumping the version leaves consumers with the cached copy.
