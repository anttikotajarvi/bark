# Entry Initializers

Status: preliminary. Nothing here is implemented. This document picks K4 from `004-initializer-design.md`, with a reserved `"default"` key (C5), and sketches its syntax and resolution. It replaces the global `initializers` mapping currently on `Barkfile`.

## 1. Decision

Initializers live on an **entry**: an object that says what a graph node holds. An entry has a schema and a single `initializers` mapping. The key `"default"` is what a bare `bark add` runs.

There is no global registry. An initializer is addressed by the path being created plus a name local to that path's node.

## 2. Syntax

```pkl
import "@bark/Meta.pkl"
import "schemas/Log.pkl"
import "schemas/Product.pkl"

local product = new Meta.Entry {
  schema = Product
  initializers {
    ["default"] = import("initializers/NewProduct.pkl")
    ["alt"] = import("initializers/AltProduct.pkl")
  }
}

graph = Meta.Dir(new Meta.Children {
  ["products"] = Meta.Table(product)
  ["logs"] = Meta.Table(Log)    // bare schema: core default only
  ["archive"] = Meta.Dir(new Meta.Children {
    ["recalled-products"] = Meta.Table(product)
  })
})
```

- `Meta.Table` and `Meta.Index` take `Module | Meta.Entry`. A bare schema means an entry holding only the core default.
- An entry is reused through a `local`, so one declaration covers every table that holds it (S7).
- Two tables with the same schema but different defaults use two entries (S15).

## 3. Model

```pkl
class Entry {
  schema: Module
  initializers: Mapping<String, FileInitializer | DirInitializer> = new {
    ["default"] = derivedInit(schema)
  }
}
```

`derivedInit(schema)` produces a file that only amends the schema, through an import path relative to the new file.

The override rules come from Pkl amending, so bark adds no precedence rules:

| Barkfile | Effect |
|---|---|
| `initializers` not set | Core default only |
| `initializers { ["alt"] = ... }` | Core default plus `alt` |
| `initializers { ["default"] = ... }` | Custom default replaces the core one |
| `initializers = new Mapping { ["alt"] = ... }` | No default. A bare `bark add` fails and lists `alt` |

`"default"` is reserved. `--init=default` is the same as no flag.

`TableNode` and `IndexNode` hold an `Entry` instead of `_schema`. `initializers` holds modules, so it must be `hidden` or left out of the barkfile's rendered `output`.

## 4. Resolution

`bark add <path> [--init=<name>]`:

1. Resolve `<path>` through `graph` to a node slot. A Table entry is a file, `<path>.pkl`. A Collection entry is a directory, `<path>/`.
2. Take that node's entry. Look up `<name>`, or `"default"` if no name was given.
3. Check that the initializer's shape matches the slot: `FileInitializer` for a file, `DirInitializer` for a directory.
4. Evaluate it with `path` set, and get a mapping of file paths to text.
5. The CLI refuses paths outside the repo, refuses existing files, and writes.

The core function becomes `initialize(path: String, name: String?)` on `Barkfile`, resolving through `graph` rather than a name registry.

Errors:

- The path matches no slot: name the nearest node and what it holds.
- Unknown name: list the names this node offers (S4).
- Shape mismatch: name the slot's shape and the initializer's.

Listing and completion read the keys of `entry.initializers` for the resolved node, without evaluating any initializer (S13).

## 5. Related operations

- `bark insert <path> --init=<file>`: no graph check. For loose paths (S12). The initializer is given as a file path, since nothing indexes it.
- `bark run <script>`: when the name or the set of entries is computed (`006-scripts.md`). `bark.add` in a script takes the same names as `--init`.

## 6. Scenarios from 004

| ID | Result |
|---|---|
| S1 core default | `["default"]` from `derivedInit` |
| S2 custom default | `["default"]` on the entry |
| S3 named | `--init=<name>` looks up the node's entry |
| S4 wrong name | Error listing the entry's names |
| S5 plain via name | Lost once the default is overridden. Add a core `["plain"]` only if asked |
| S6 others untouched | Bare schemas keep the core default |
| S7 one declaration, many tables | `local` entry |
| S8 one schema, two shapes | Separate entries |
| S13 listable | Keys of `entry.initializers` |
| S14 one place for all defaults | Not covered. A user base `Entry` class or a `local` template is the workaround |
| S15 per-table defaults | Separate entries |

## 7. Open questions

1. **Collections (S11).** `Meta.Collection` takes an entry *node*, not a schema. Where do its initializers live: on the Collection, or on the inner node? What does its derived default create: the directory, the `index.pkl` of an inner IndexedDir, empty child directories?
2. **Shape typing.** A Table entry holding a `DirInitializer` is caught at `bark add` time. Should `FileEntry`/`DirEntry` (or a type constraint per node) catch it at evaluation instead?
3. **Derived default import path.** `derivedInit` needs the schema's repo-relative path, but only has its absolute URI. Either the core derives the repo root from the barkfile's URI, or the CLI passes it in.
4. **Folder helper.** `Meta.named(import*("initializers/product/*.pkl"))` would key initializers by file stem, with `default.pkl` as the default. Add now or later?
5. **Should `bark insert` exist** before a real loose-path case appears?
