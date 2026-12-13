# Hooks

Status: preliminary. Nothing here is implemented. This document refines section 4 of `005-cli-revision.md` and shows how hooks fit with initializers (`007-entry-initializers.md`) and scripts (`006-scripts.md`).

## 1. Overview

Bark has two extension points and two kinds of input:

| | What it is | Who writes it |
|---|---|---|
| Initializer | Template for one new entry, run by `bark add` | User, in Pkl |
| Script | Plan of operations, run by `bark run` | User, in Pkl |
| `bark:` resources | Read-only context: time, environment, project snapshot, args | Built into the CLI |
| `bark-hook:` resources | Output of a user command: fetch data, generate IDs, anything with side effects | User, declared in the barkfile, approved before running |

Initializers, scripts and data files stay pure Pkl. Anything Pkl cannot compute comes in through a read. Both kinds of read are answered in every bark operation, including projection. Bark's own reads need no approval. Hooks run user commands, so they do.

```txt
bark add / bark run
  └─ CLI evaluates the barkfile, finds the initializer or script
      └─ approves the hooks it declares (prompt or stored approval)
          └─ evaluates it; reads of bark: and bark-hook: are answered by the CLI
              └─ files or operations come back as data
                  └─ validate, then write
```

## 2. Declaring hooks

Hooks are declared as data on the barkfile. A hook name only selects a declared command, so Pkl code can never make the CLI run an arbitrary command.

```pkl
hooks {
  ["FetchProduct"] {
    command = List("python3", "hooks/fetch_product.py")  // argv, run from the repo root
    fingerprint = List("hooks/fetch_product.py")         // files whose contents are approved
    timeout = 30.s
  }
}
```

- `command` is an argv list, not a shell string.
- `fingerprint` lists the files that make up the hook. The approval covers `command` and the contents of these files.

## 3. Calling hooks

The raw form is a read:

```pkl
local raw = read("bark-hook:FetchProduct?args=<base64 JSON>").text
```

The core ships typed wrappers, so users never build URIs by hand:

```pkl
// core/Hooks.pkl
function text(name: String, args: Mapping<String, Any>): String
function json(name: String, args: Mapping<String, Any>): Dynamic
```

Arguments are rendered as JSON and base64-encoded into the URI, which avoids URL-encoding rules. Users build their own typed libraries on top:

```pkl
// .bark/lib/products.pkl
import "@bark/Hooks.pkl"

class ProductInfo {
  name: String
  price: Number
}

function fetch(id: String): ProductInfo =
  Hooks.json("FetchProduct", new Mapping { ["id"] = id }).toTyped(ProductInfo)
```

The command receives the arguments as JSON on stdin. Its stdout is the resource's content, and its stderr is passed to the user. A non-zero exit or a timeout makes the read fail. Evaluation then fails and nothing is written, because writes only happen after evaluation (`006-scripts.md` section 3).

## 4. Approval

### Declared up front

An initializer or script lists the hooks it may call:

```pkl
// .bark/initializers/FetchedProduct.pkl
amends "@bark/FileInitializer.pkl"
import "../lib/products.pkl"

uses = List("FetchProduct")

local info = products.fetch(module.name)
text = """
  amends "\(module.relRoot).bark/schemas/Product.pkl"
  id = "\(module.name)"
  description = "\(info.name)"
  """
```

- Before evaluating, the CLI reads `uses`, checks the fingerprint of each listed hook, and prompts once for any that are new or changed. There are no prompts mid-evaluation, and a declined hook means nothing is evaluated at all (S10).
- A read of a hook not listed in `uses` fails. That keeps the declarations honest, and lets listing and completion say which hooks an initializer uses without running it (S13).
- Pkl is lazy, so a declared hook might never be read. It is approved but does not run. That is fine.

### At call time

Approval can only be checked before evaluation, from declarations, or when the hook is first read. It cannot be inferred from the code.

A read from anywhere without a `uses` list, e.g. a data file during projection, is checked when it happens. If the hook is not approved, the CLI prompts while Pkl waits for the read. A declined prompt fails the read, and evaluation fails. `uses` is therefore an early check for initializers and scripts, not the only way to approve.

### Fingerprint and storage

- The fingerprint is a hash of `command`, `timeout` and the contents of the `fingerprint` files.
- Approvals are stored outside the repo, in the user's config directory, keyed by repo and hook name. A repo must not be able to ship its own approvals.
- A changed fingerprint means a new prompt.
- Non-interactive runs fail on an unapproved hook unless given `--approve-hooks`.

## 5. Where hooks are available

In every bark operation, including `bark project`. A data file can read a hook directly:

```pkl
// products/P1.pkl
amends "../.bark/schemas/Product.pkl"
import "../.bark/lib/inventory.pkl"

id = "P1"
currentInventoryStatus = inventory.status(id)   // reads bark-hook:FetchInventory
```

This is allowed but has costs. The barkfile author takes them on by declaring the hook.

- **Plain `pkl` cannot evaluate the file.** It has no `bark-hook:` reader, so `pkl eval products/P1.pkl` fails. Static LSP features still work. Only evaluation needs bark.
- **Projection stops being reproducible.** Its output depends on whatever the hook returns. Two runs, or a run in CI, can differ.
- **Fresh clones and CI need approval.** `bark project` fails on an unapproved hook unless given `--approve-hooks`.
- **Cost scales with entries.** A hook read per entry spawns a process per entry. Prefer one call that returns everything, e.g. `FetchInventory` with no arguments, indexed by ID in Pkl. The read is cached, so the command runs once.

Within one operation, the CLI answers repeated reads of the same URI from its own cache, not by rerunning the command. Projection evaluates data files more than once (preprocess, then projection), and Pkl's cache alone does not cover that.

`--no-hooks` disables hook reads for one operation, so a reproducible run can be required, e.g. in CI. What a hook read does under it is open (section 9).

Keeping hook output out of the projection stays an option: an initializer or script fetches it once and writes it into the entry.

## 6. The standard library

`bark:` resources are read-only and built into the CLI. They need no approval. A core module wraps them:

```pkl
// core/BarkLib.pkl
function time(): String                  // ISO 8601, fixed for the whole operation
function unixTime(): Int
function env(name: String): String?
function project(): Dynamic              // the projection snapshot (006 section 3)
function args(): Mapping<String, String> // --set key=value
```

- Values are fixed for the whole operation. Pkl caches reads by URI, and the CLI answers every read of the same URI with the same value. `time()` called twice returns the same instant.
- For the same reason, something like `uuid()` needs a key, e.g. `uuid("product")`. Different keys give different values, and the same key gives the same value.
- `env` could be restricted by an allowlist in the barkfile. Open question.
- Like hooks, `bark:` reads are only answered by the CLI. Under plain `pkl` they fail, with the same costs as section 5.

## 7. Sandbox

Hooks are only a real boundary if Pkl has no other way out. The CLI's evaluator restricts:

- allowed resources: `bark:`, `bark-hook:`, `file:` inside the repo, `package:`, `prop:`. No `https:` and no `env:`; environment goes through `bark:`.
- allowed modules: the repo, the core package, and its dependencies.

So network access, and anything else with side effects, only happens through an approved hook.

## 8. Caching across operations

The CLI keeps one evaluator alive (`005-cli-revision.md`). If Pkl caches resources for the evaluator's whole lifetime, a second `bark add` in the same session would get the first one's hook output and time. Either create an evaluator per operation, or add an operation ID to every `bark:` and `bark-hook:` URI. Still unverified, as noted in 005.

## 9. Open questions

1. **`uses` on the barkfile too?** Should the barkfile itself be able to call hooks, e.g. to compute `config`, or only initializers and scripts?
2. **Environment allowlist.** Should `BarkLib.env` read any variable, or only those listed in the barkfile?
3. **Hook output format.** Only text, with `json` parsed in Pkl? Or should a declared `output = "json"` be validated by the CLI first?
4. **Arguments in the fingerprint.** Approval covers the command, not the arguments. Is that enough, or should some hooks prompt per call?
5. **Hooks calling bark.** Should a hook command be able to run `bark` itself (e.g. `bark project`) while an operation is in progress?
6. **`--no-hooks` behaviour.** Whether a hook read under `--no-hooks` fails the operation or is answered some other way. Decide while implementing.
7. **Fallback under plain `pkl`.** Could the core wrappers use `read?` to return `null` outside bark, so data files still evaluate under plain `pkl`? That depends on how Pkl treats a read with an unknown scheme, which is unverified.
