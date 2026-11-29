# Initializer Design

Status: open. Sections 1 to 5 are the analysis. Section 6 is a proposal that depends on the answers to the questions in section 7.

Each shape proposed so far fixed the last objection and created a new one: reserved names, precedence rules, routing code, dual definitions. This document fixes the target first. It lists the scenarios that any design must pass, then derives candidates from independent design choices instead of picking shapes by hand.

## 1. Scenarios

These are the acceptance tests, using the example repo (`example/.bark/registry.pkl`). Priority: **must**, **nice**, or **out**. A priority marked *(assumed)* is waiting on an answer in section 7.

| ID | Invocation and state | Expected | Priority |
|---|---|---|---|
| S1 | `bark add products/P1`, no customisation | Core default: `products/P1.pkl` amending the Product schema | must |
| S2 | `bark add products/P1`, Product has a custom default | Product's default runs | must *(assumed)* |
| S3 | `bark add products/P1 --init=fetch`, `fetch` applies to Product entries | `fetch` runs | must |
| S4 | `bark add company/logs/L1 --init=fetch` | Error naming the initializers that do apply | must |
| S5 | `bark add products/P1 --init=<plain>` while Product's default has a `prepare` | Plain entry, no hook | nice |
| S6 | `bark add company/logs/L1`, only Product customised | Core default for Log | must |
| S7 | Product is used by 5 tables (`products`, `archive/...`) | One declaration covers all 5 | must |
| S8 | One schema is used as a table entry and as an index | Separate initializers per shape; no wrong shape | nice |
| S9 | `prepare` approved | Hook output (stdout, temp-file paths) reaches `generate` | must |
| S10 | `prepare` declined at the fingerprint prompt | Abort, nothing written | must |
| S11 | `bark add` on a `dir`, `tableDir` or `collectionDir` path | Defined behaviour: clear error, or the directory is created | must |
| S12 | `bark add unknown/x` (loose path) | Not handled by `add`; a later `bark insert --role` | out *(assumed)* |
| S13 | CLI lists or completes initializers for a path and shows which is the default | Answered from data, without running user code | must |
| S14 | Change the default for every table entry at once | One place | nice |
| S15 | `products` and `archive/recalled-products` (same schema) want different defaults | Possible without routing code | ? *(open)* |

Settled earlier, so not scenarios: fingerprinting covers safety; bare `--init` (no value) is dropped; `generate` may read temp files that `prepare` points to.

## 2. Domain model

| Concept | Intrinsic | Key | Call-time input |
|---|---|---|---|
| Graph node | node type, schema | position in the graph | none |
| Path | none | none | logical path (the CLI argument) |
| Initializer | output shape (file or dir), schemas it can make, `prepare`, `generate` | name | `InitializerContext`: path info, config, hook output |
| Default | none: it is a *choice* among initializers | whatever owns the choice | none |

Information flow today:

```txt
graph node ──PathResolver──> PathInfo(role, schema) ──match target──> initializers ──select──> generate ──> files
     ^ node identity dropped here           ^ rebuilt here by comparing (role, schema)
```

Information that is lost and then rebuilt is the main finding:
- PathResolver flattens the node to `(role, schema)`. The node itself is the thing that knows which entry it holds.
- Initializers are then matched back against `(role, schema)` through `target`.
- Every precedence rule discussed so far ("schema default beats role default") is a rule for rebuilding that lost link.

`PathRole` mixes two things: the output shape (file vs dir) and the position (dir, collectionDir, ...). `core/sys/GraphModel.pkl:43` already says so: "This naming feels sloppy and might to indicate a possible underlying inadequacy of the node system."

## 3. Design space

Each axis is an independent choice.

| Axis | Options |
|---|---|
| A. Where declared | A1 global registry · A2 on the schema reference · A3 on the graph node · A4 on an entry-kind object that nodes reference |
| B. How selected | B1 key lookup · B2 filter (`target`) plus precedence · B3 user routing code |
| C. How the default is represented | C1 reserved global name · C2 pointer mapping · C3 `isDefault` flag · C4 role fallback only · C5 `"default"` key in the owner's mapping |
| D. Where the shape comes from | D1 lookup key · D2 initializer attribute · D3 derived from the node or entry kind |
| E. Prepare coupling | E1 part of the initializer · E2 separate named hooks |

## 4. Pruning and candidates

Hard invariants, which remove options without scoring:
- **I1 unique by construction:** removes C3, because flags can be duplicated.
- **I2 listable without running user code (S13):** removes B3 as the main selection mechanism.
- **I3 one definition per initializer:** removes C2 whenever the defaults are inline objects rather than names.
- **S2 must:** removes C4 when it is the only default mechanism.
- **E2 hooks with template routing:** needs B3 to connect hook output to files, so I2 removes it for now. Revisit when more hook kinds exist.

Four candidates survive. Each is written for the example below.

### K1: global, keyed (A1 B1 C5 D1 E1)

```pkl
initializers {
  ["tableEntry"] {
    [schemas.product.path] {
      ["default"] { prepare { ... }; generate = ... }
      ["fetch"] { prepare { ... }; generate = ... }
    }
  }
}
// core: roleDefaults["tableEntry"], used when the schema has no "default"
```

Lookup goes through `[role][schema.path][name]`, then the core role default.

### K2: global, flat with target (A1 B2 C2 D2 E1)

```pkl
initializers {
  ["product"] { target { role = "tableEntry"; schema = schemas.product }; prepare { ... }; generate = ... }
  ["fetch"] { target { role = "tableEntry"; schema = schemas.product }; generate = ... }
}
defaults { ["tableEntry"] { [schemas.product.path] = "product" } }
```

Lookup filters by `target`, the default comes from the pointer, and the core role default is the fallback.

### K3: on the schema reference (A2 B1 C5 D2 E1)

```pkl
local schemas = new {
  product = Meta.schema("schemas/Product.pkl") {
    initializers {
      ["default"] { role = "tableEntry"; prepare { ... }; generate = ... }
      ["fetch"] { role = "tableEntry"; generate = ... }
    }
  }
}
```

Lookup goes through `schema.initializers[name]` with the role checked, then the core role default.

### K4: entry kind on the node (A4 B1 C5 D3 E1)

```pkl
local product = Meta.TableEntry(schemas.product) {
  initializers {
    ["default"] { prepare { ... }; generate = ... }
    ["fetch"] { generate = ... }
  }
}
graph = Meta.Dir(new Meta.Children {
  ["products"] = Meta.Table(product)
  ["archive"] = Meta.Dir(new Meta.Children { ["recalled-products"] = Meta.Table(product) })
})
```

Lookup goes through `node.entry.initializers[name]`. The core fills in `"default"` per kind when the user leaves it out.

### Scoring

Rows: pass (✓), fail (✗), pass with a cost (~).

| | K1 | K2 | K3 | K4 |
|---|---|---|---|---|
| S1 core default | ✓ | ✓ | ✓ | ✓ |
| S2 schema default | ✓ | ✓ | ✓ | ✓ |
| S3 named | ✓ | ✓ | ✓ | ✓ |
| S4 wrong name errors | ✓ | ✓ | ✓ | ✓ |
| S5 plain via name | ~ needs a name fallback from schema to role level | ✓ core entries are named | ~ needs a fallback from schema to core names | ✓ core names merged into each kind |
| S6 others untouched | ✓ | ✓ | ✓ | ✓ |
| S7 one declaration for 5 tables | ✓ | ✓ | ✓ | ~ through a local; inline kinds diverge silently |
| S8 two shapes of one schema | ✓ | ~ needs `defaults` keyed by role | ✗ one `"default"` per schema | ✓ separate kinds |
| S9, S10 prepare | ✓ | ✓ | ✓ | ✓ |
| S11 schemaless roles | ~ same for all candidates: define a directory template or an error | ~ | ~ | ~ |
| S13 listable | ✓ | ✓ | ✓ | ✓ no matching at all |
| S14 role-wide override | ✓ `roleDefaults` | ✓ | ~ separate context mapping | ~ user base kind, or core default per shape |
| S15 per-table difference | ✗ | ✗ | ✗ | ✓ different kinds |

Costs that the table doesn't show:
- **K1:** keys nested 3 deep. Schemas are keyed by path string.
- **K2:** two structures, initializers plus default pointers. Keeps the `target` rebuild described in section 2.
- **K3 and K4:** put function values inside the graph. `core/scripts/registry.pkl` renders the graph with `PcfRenderer`, which can't render functions. The `initializers` property must therefore be `hidden`, or the renderer needs a converter. (`SchemaImports.pkl` dedupes schemas by file URI, so extra fields on `Schema` don't affect it.)
- **K4:** a new concept, `Meta.TableEntry` / `Meta.IndexEntry`, and a change to the graph syntax (`Table(product)` instead of `Table(schemas.product)`).

## 5. Ground check

K1, K2 and K3 all fail the same scenario, S15. They also share the same rebuilding step from section 2: each one finds initializers by `(role, schema)` after the node has been dropped. Only K4 keeps the node's link to what it holds.

So the fault is upstream, not in initializers. The graph has no name for "the kind of entry this node holds". That entry kind would own:
- the shape (file or dir), which removes the shape half of `PathRole`;
- the schema;
- the initializers, including the default.

`PathRole` would be left describing only position, which is the part `GraphModel.pkl:43` was unsure about.

If S15 is **out**, this upstream gap does no harm for now, and K1 is the simplest global design: pure key lookup, no `target` and no pointers.

## 6. Proposal (pending section 7)

- **S15 must:** choose K4, and add the entry kind to the graph model before reworking initializers.
- **S15 out:** choose K1. Record the entry-kind finding under "revisit when": when per-table behaviour is first needed, or when `PathRole` is next reworked.

Either way, E2 (separate named hooks) is deferred. Revisit when there is more than one kind of hook.

## 7. Open questions

1. Is S15 (different defaults for two tables that share a schema) wanted? This question decides between K1 and K4.
2. Is S2 (a schema-specific default on a bare `bark add`) a must? If not, K1 reduces to role defaults plus names.
3. Is S12 (loose paths) out of `add`, as assumed?
4. S11: should `add` on a schemaless directory role create the directory, or refuse?
