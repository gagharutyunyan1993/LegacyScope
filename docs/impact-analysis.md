# Impact Analysis

The `backend/internal/impact` package finds which entities may be affected by a change and provides source evidence for each dependency in the path.

```go
func Analyze(g *graph.Graph, diagnostics []model.Diagnostic, target string) (*model.ImpactResult, error)
```

The analysis uses only the [dependency graph](dependency-graph.md) and project diagnostics. It leaves its inputs untouched, requires no source files and imports only `model` and `graph`. Its result becomes part of the [report](data-model.md#analysisresult).

The result identifies potential effects of a change. Whether a specific change actually breaks the code requires further review.

## Targets

| Target | Supported |
|---|---|
| Program or procedure, also external | Yes |
| Copybook, also if it is `FAILED` or `SKIPPED` | Yes |
| Table or column | Yes |
| Column that the code never names | If some code [uses all columns](#all-columns) of its table |
| Variable | No: its uses are not tracked, so an empty result would be misleading |
| Source file of a program | No: the program is the target |
| File with an unknown role | No |

Unsupported targets, including nonexistent entities, return an error identifying the target and the reason. An empty result means that the target is valid and has no dependents.

## Search

The analysis follows incoming dependencies, starting at the entity being changed.

The following example uses part of `03-program-calls` with the target `program:LEDGER`.

```mermaid
flowchart LR
    ORDER[Program ORDER] -->|CALLS dep:3| PAYMENT[Program PAYMENT]
    ORDER -->|CALLS dep:4| PAYMENT
    PAYMENT -.->|owns| RECORD[Procedure RECORDPAYMENT]
    RECORD -->|CALLS dep:1| LEDGER[Program LEDGER]

    style LEDGER fill:#ffb4b4,color:#111
    style RECORD fill:#ffe3a3,color:#111
    style PAYMENT fill:#ffe3a3,color:#111
    style ORDER fill:#bddfff,color:#111
```

| Affected entity | Distance | Path |
|---|---|---|
| `procedure:PAYMENT.RECORDPAYMENT` | 1 | `dep:1` |
| `program:PAYMENT` | 1 | `dep:1` |
| `program:ORDER` | 2 | `dep:1`, `dep:3` |

The distance is the number of dependencies in the path. The path begins at the target. Ambiguous dependencies are followed like exact ones.

### Start

The search starts with the target and its applicable members.

| Target | The search begins at |
|---|---|
| Program | The program and its procedures |
| Copybook | The copybook and its procedures |
| Procedure | The procedure |
| Table | The table and its columns |
| Column | The column, and the dependencies on its table with `allColumns` |

The result excludes these starting entities because they are themselves part of the change.

### Owners

An affected procedure also affects its owner (program or copybook). Following ownership leaves the distance and path unchanged. If the target is a procedure, its owner has distance 0 and an empty path. This is the only item without its own evidence.

The search adds a program's procedures only when the program is the target.

### Cycles

Every entity is listed once, and the search does not return to the target. The example `08-circular-dependencies` illustrates a three-program cycle with the target `file:copybooks/address.rpgleinc`.

```mermaid
flowchart LR
    STOCKCHK[Program STOCKCHK] -->|CALLS dep:8| REORDER[Program REORDER]
    REORDER -->|CALLS dep:7| ORDALLOC[Program ORDALLOC]
    ORDALLOC -->|CALLS dep:4| STOCKCHK
    ORDALLOC -->|INCLUDES dep:5| CUSTOMER[Copybook customer.rpgleinc]
    CUSTOMER -->|INCLUDES dep:2| ADDRESS[Copybook address.rpgleinc]

    style ADDRESS fill:#ffb4b4,color:#111
```

| Affected entity | Distance | Path |
|---|---|---|
| `file:copybooks/customer.rpgleinc` | 1 | `dep:2` |
| `program:ORDALLOC` | 2 | `dep:2`, `dep:5` |
| `program:REORDER` | 3 | `dep:2`, `dep:5`, `dep:7` |
| `program:STOCKCHK` | 4 | `dep:2`, `dep:5`, `dep:7`, `dep:8` |

The diagram omits other dependencies, including the include from `address.rpgleinc` to `customer.rpgleinc` that would lead the search back to its target.

## Choice of the path

Each entity has exactly one path, chosen by these rules.

1. Choose the path with the fewest dependencies.
2. Break ties by comparing numeric dependency IDs in sequence from the target. The IDs can have arbitrary size, so `dep:9` comes before `dep:10`.

| Paths | Chosen |
|---|---|
| `[100]` and `[1, 2]` | `[100]` |
| `[2, 50]` and `[3, 1]` | `[2, 50]` |
| `[5, 8, 1]` and `[5, 7, 99]` | `[5, 7, 99]` |

An ordinary breadth-first search keeps the first path it finds. This can violate the tie-breaking rule. In `11-order-demo`, `ORDER` depends on the table `CUSTOMERS` through `dep:5` and on its column `NAME` through `dep:4`. If the table is the target, both dependencies are one step from the start. The lower ID `dep:4` must win even though the table comes first.

```mermaid
flowchart LR
    ORDER[Program ORDER] -->|READS dep:4| NAME[Column NAME]
    ORDER -->|READS dep:5| CUSTOMERS[(Table CUSTOMERS)]
    ORDER -->|REFERENCES dep:6| ID[Column CUSTOMER_ID]
    CUSTOMERS -.->|has| NAME
    CUSTOMERS -.->|has| ID

    style CUSTOMERS fill:#ffb4b4,color:#111
    style NAME fill:#ffb4b4,color:#111
    style ID fill:#ffb4b4,color:#111
```

The search proceeds in order of increasing distance.

1. It collects all entities at the next distance. If there are several ways to one of them, the better path replaces the other one.
2. It adds the owners of the procedures among them, with the same rule.
3. It sorts these entities by path and gives them ranks. Equal paths, such as those of a procedure and its owner, have the same rank.

The search compares paths by their predecessor's rank and their final dependency ID. Each entity stores its predecessor, allowing full paths to be reconstructed at the end without copying them during the search.

## All columns

A dependency on a table alone does not imply a dependency on its individual columns. Named columns have their own dependencies. Dependencies marked [`allColumns`](data-model.md#dependency), such as `SELECT *` or `dcl-f`, may use any column.

| Target | Dependencies at the beginning |
|---|---|
| Column that the code names | Those on the column, and those on the table with `allColumns` |
| Column that the code never names | Those on the table with `allColumns`; if there are none, the target is an error |

A column that the code never names is not in the graph and is not added to it. Its table is therefore taken from its [identifier](data-model.md#identifiers), which must be valid UTF-8 and have the canonical form: `column:SALES%2EORDERS.NET%2ETOTAL` belongs to `table:SALES%2EORDERS`, and `column:SALES.ORDERS.TOTAL` to `table:SALES.ORDERS`. The case matters. In all other places, identifiers have no meaning for the analysis.

## Completeness

`complete` is `false` if any project diagnostic has [`mayHideDependencies`](data-model.md#diagnostic-codes), including diagnostics in unaffected files. A dynamic call in one of those files could still reach the target. `AMBIGUOUS_REFERENCE`, `CIRCULAR_INCLUDE` and `CONDITIONAL_COMPILATION` alone leave the result complete.

## Result

Items are sorted by distance and then identifier. Lists are never `nil`. Results are deterministic, and multiple analyses can use the same graph concurrently.

## Complexity

V is the number of entities that are found, E the number of dependencies on them, and P the total length of all paths in the result.

| Part | Time | Memory |
|---|---|---|
| Search | O(E + V log V) comparisons | O(V), and for a moment the dependencies on one entity |
| Result | O(P + V log V) | O(P) |

P can grow much larger than V because the result contains the complete path for each item. A chain of 2,000 programs produces about two million identifiers across all paths. [`TestPerformanceSearch`](testing.md#performance) checks search scaling, and benchmarks measure the search and result construction separately.
