# Scripts

Status: preliminary. Nothing here is implemented or scheduled. This document exists to constrain the design of the CLI verbs (`add`, `insert`, `rm`, `mv`) so that scripts can be added later without reworking them.

## 1. Purpose

Some operations need logic that does not belong in the graph or in an initializer:

- choosing an entry's name, e.g. from an ID taxonomy;
- creating several entries at once;
- moving entries, e.g. archiving a discontinued product.

A script is a user-written Pkl module, run with `bark run <name>`, that decides which bark operations to perform. Scripts are addressed by file name, so they need no registry.

## 2. Shape: deferred operations

A script does not perform operations. It returns them as data, and the CLI applies them.

```pkl
// .bark/scripts/new-product.pkl
amends "@bark/Script.pkl"
import "@bark/bark.pkl"
import "taxonomy.pkl"

local id = taxonomy.id(read("bark:now").text, read("bark:project"))

ops {
  bark.add("products/\(id)")
  (bark.add("products/\(id)-spec")) { text = "..." }
  when (args.containsKey("replaces")) {
    bark.mv("products/\(args["replaces"])", "archive/discontinued-products/\(args["replaces"])")
  }
}
```

- `ops` is an ordered `Listing` of operation objects.
- `bark.add`, `bark.rm` and `bark.mv` are helpers that return operation objects. Pkl functions have no optional parameters, so options are set by amending the result.
- `args` holds `--set key=value` pairs.
- Reads go through `bark:` resources (`bark:project`, `bark:now`). They are read-only.

## 3. Semantics

- **One snapshot.** Every read sees the repo as it was before the script ran. A script cannot see the effects of its own operations.
- **Validate, then apply.** The CLI simulates the whole list in order against the snapshot and applies each verb's own checks. `rm x` followed by `add x` is valid. If any operation fails its check, nothing is written.
- **No return values.** Operations return nothing to the script. A script branches only on the snapshot and `args`. If something fails, the script fails.
- **A CLI verb is a one-operation plan.** `bark add products/P1` and a script containing `bark.add("products/P1")` go through the same engine.

Writes are not atomic on disk. An I/O error during apply can leave partial changes. Staging to a temporary directory would fix this if it matters.

## 4. Rejected: procedural scripts

Performing operations during evaluation, e.g. `read("bark:add products/P1")` wrapped in a typed helper, was rejected:

- Pkl is lazy. An operation that nothing references never runs, and two operations with no data dependency run in an undefined order. Forcing the order means threading each result into the next call.
- Pkl caches resources by URI, so reading the project after a write returns stale data unless every URI is made unique.
- Pkl has no try/catch, so a script can react only to failures encoded by hand in a result value. A thrown error stops evaluation after earlier writes have already landed.

Logic that needs to react to results (retries, prompts, external services) belongs in an external program that calls the CLI verbs. Bark does not design for that case.

Reads through `bark:` resources are fine, because they have no side effects. Hooks (`005-cli-revision.md` section 4) are the one sanctioned exception: their effect is approved by the user and their output is data.

## 5. Constraints on the CLI verbs

These hold for every verb from now on, so that scripts stay possible:

1. Every verb's input can be written as a Pkl object: plain fields, no flags that only make sense on a command line.
2. A verb's checks are a function of the snapshot and the operation, so the engine can simulate a list of operations before writing anything.
3. A verb's result is a list of filesystem changes. It returns nothing that a later operation would need to read.
4. Verbs are applied through one engine. Running a verb directly is a one-operation plan.

## 6. Open questions

1. What `mv` does to references into the moved entry: rewrite imports, or refuse while referenced.
2. Whether operations can target directories (Collection and IndexedDir entries) or only files.
3. Whether `args` stays a free `Mapping<String, String>` or a script declares a class the CLI checks `--set` against.
4. Whether `bark.add` in a script may override the node's template with `text`, or only select from what the node offers.
