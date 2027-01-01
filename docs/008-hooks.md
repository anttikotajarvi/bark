# Hooks

Status: hooks work (`core/Hooks.pkl`, `internal/hooks`), but any declared hook runs without asking. Approval (section 1) and the sandbox (section 3) are not implemented, and approval is due a replan. It was designed when a hook's `command` was a fixed argv list; it is now a function of the call's arguments.

## 1. Approval

### Declared up front

An initializer or script lists the hooks it may call, e.g. `uses = List("FetchProduct")`.

- Before evaluating, the CLI reads `uses`, checks the fingerprint of each listed hook, and prompts once for any that are new or changed. There are no prompts mid-evaluation, and a declined hook means nothing is evaluated at all.
- A read of a hook not listed in `uses` fails. That keeps the declarations honest, and lets listing and completion say which hooks an initializer uses without running it.
- Pkl is lazy, so a declared hook might never be read. It is approved but does not run. That is fine.

### At call time

Approval can only be checked before evaluation, from declarations, or when the hook is first read. It cannot be inferred from the code.

A read from anywhere without a `uses` list, e.g. a data file during projection, is checked when it happens. If the hook is not approved, the CLI prompts while Pkl waits for the read. A declined prompt fails the read, and evaluation fails. `uses` is therefore an early check for initializers and scripts, not the only way to approve.

### Fingerprint and storage

- The fingerprint is a hash of `command`, `timeout` and the contents of the `fingerprintDeps` files.
- Approvals are stored outside the repo, in the user's config directory, keyed by repo and hook name. A repo must not be able to ship its own approvals.
- A changed fingerprint means a new prompt.
- Non-interactive runs fail on an unapproved hook unless given `--approve-hooks`.

## 2. Where hooks are available

In every bark operation, including `bark project`. A data file can read a hook directly:

```pkl
// products/P1.pkl
amends "../.bark/schemas/Product.pkl"
import "../.bark/lib/inventory.pkl"

id = "P1"
currentInventoryStatus = inventory.status(id)   // calls the FetchInventory hook
```

This is allowed but has costs. The barkfile author takes them on by declaring the hook.

- **Plain `pkl` cannot evaluate the file.** It has no `bark-hook:` reader, so `pkl eval products/P1.pkl` fails. Static LSP features still work. Only evaluation needs bark.
- **Projection stops being reproducible.** Its output depends on whatever the hook returns. Two runs, or a run in CI, can differ.
- **Cost scales with entries.** A hook read per entry spawns a process per entry. Prefer one call that returns everything, e.g. `FetchInventory` with no arguments, indexed by ID in Pkl. The read is cached, so the command runs once.

`--no-hooks` makes every hook read fail, so a reproducible run can be required, e.g. in CI.

Keeping hook output out of the projection stays an option: an initializer or script fetches it once and writes it into the entry.

## 3. Sandbox

Hooks are only a real boundary if Pkl has no other way out. The CLI's evaluator should restrict:

- allowed resources: `bark:`, `bark-hook:`, `file:` inside the repo, `package:`, `prop:`. No `https:` and no `env:`; environment goes through `bark:`.
- allowed modules: the repo, the core package, and its dependencies.

So network access, and anything else with side effects, only happens through an approved hook.

## 4. Open questions

1. **`uses` on the barkfile too?** Should the barkfile itself be able to call hooks, e.g. to compute `config`, or only initializers and scripts?
2. **Arguments in the fingerprint.** Approval covers the command, not the arguments. Is that enough, or should some hooks prompt per call?
3. **Hooks calling bark.** Should a hook command be able to run `bark` itself (e.g. `bark project`) while an operation is in progress?
4. **Fallback under plain `pkl`.** Could the core wrappers use `read?` to return `null` outside bark, so data files still evaluate under plain `pkl`? That depends on how Pkl treats a read with an unknown scheme, which is unverified.
