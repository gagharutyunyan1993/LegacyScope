# Impact Analysis

This document defines the contract of the package `backend/internal/impact`. The analysis answers the main question of LegacyScope: if one entity changes, which others may be affected, and where is the proof in the code?

```go
func Analyze(g *graph.Graph, diagnostics []model.Diagnostic, target string) (*model.ImpactResult, error)
```

It works only on the [dependency graph](dependency-graph.md) and the diagnostics of the project. It reads no source code, changes nothing and imports only `model` and `graph`. The result is part of the [report](data-model.md#analysisresult).

The result shows what **may** be affected. It does not say whether a particular change would really break the code.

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

Other targets, also those that do not exist, are an error that names the target and the reason. There is no result then. An empty result means that the target exists and nothing depends on it.

## Search

Dependencies lead from the code that uses something to what is used. The analysis goes the other way: it begins at the target and follows incoming dependencies.

This is a part of the sample `03-program-calls`, seen from the target `program:LEDGER`:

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

A change of the target is also a change of its parts:

| Target | The search begins at |
|---|---|
| Program | The program and its procedures |
| Copybook | The copybook and its procedures |
| Procedure | The procedure |
| Table | The table and its columns |
| Column | The column, and the dependencies on its table with `allColumns` |

These entities have changed, so they are never listed as affected.

### Owners

If a procedure is affected, the program or copybook that owns it is affected, too. Ownership is not a dependency, so the owner has the same distance and the same path. If the target itself is a procedure, its owner has distance 0 and an empty path. This is the only item without evidence of its own.

The opposite is not true: an affected program does not affect its procedures. They are only added if the program is the target.

### Cycles

Every entity is listed once, and the search does not return to the target. This is the sample `08-circular-dependencies`, in which three programs call each other, with the target `file:copybooks/address.rpgleinc`:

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

The diagram leaves out other dependencies, for example that `address.rpgleinc` also includes `customer.rpgleinc`. It would lead back to the target.

## Choice of the path

An entity has exactly one path:

1. the one with the fewest dependencies;
2. among these, the one with the lowest numbers, compared one after the other from the target. The numbers are compared as numbers of any size, so `dep:9` comes before `dep:10`.

| Paths | Chosen |
|---|---|
| `[100]` and `[1, 2]` | `[100]` |
| `[2, 50]` and `[3, 1]` | `[2, 50]` |
| `[5, 8, 1]` and `[5, 7, 99]` | `[5, 7, 99]` |

An ordinary breadth-first search keeps the first path that it finds, which can be the wrong one. In the sample `11-order-demo`, the program `ORDER` depends on the table `CUSTOMERS` through `dep:5` and on its column `NAME` through `dep:4`. If the table is the target, both are parts of the start, and `dep:4` must win although the table comes first:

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

The search therefore goes one distance after the other:

1. It collects all entities at the next distance. If there are several ways to one of them, the better path replaces the other one.
2. It adds the owners of the procedures among them, with the same rule.
3. It sorts these entities by path and gives them ranks. Equal paths, such as those of a procedure and its owner, have the same rank.

To compare two paths, it is enough to compare the ranks of the entities before the last step and then the last dependencies. No path is copied during the search; every entity only knows the previous one. The paths are built at the end.

## All columns

A dependency on a table does not affect its columns in general, because the columns that the code names have dependencies of their own. The exception are dependencies with [`allColumns`](data-model.md#dependency), such as `SELECT *` or `dcl-f`: they may use any column.

| Target | Dependencies at the beginning |
|---|---|
| Column that the code names | Those on the column, and those on the table with `allColumns` |
| Column that the code never names | Those on the table with `allColumns`; if there are none, the target is an error |

A column that the code never names is not in the graph and is not added to it. Its table is therefore taken from its [identifier](data-model.md#identifiers), which must be valid UTF-8 and have the canonical form: `column:SALES%2EORDERS.NET%2ETOTAL` belongs to `table:SALES%2EORDERS`, and `column:SALES.ORDERS.TOTAL` to `table:SALES.ORDERS`. The case matters. In all other places, identifiers have no meaning for the analysis.

## Completeness

`complete` is `false` if any diagnostic of the project has [`mayHideDependencies`](data-model.md#diagnostic-codes), also if its file is not affected: nobody knows what a dynamic call in it would lead to. `AMBIGUOUS_REFERENCE`, `CIRCULAR_INCLUDE` and `CONDITIONAL_COMPILATION` alone leave the result complete.

## Result

The items are sorted by distance and then by identifier. The lists are never `nil`. The same graph always gives the same result, and several analyses can run on it at the same time.

## Complexity

V is the number of entities that are found, E the number of dependencies on them, and P the total length of all paths in the result.

| Part | Time | Memory |
|---|---|---|
| Search | O(E + V log V) comparisons | O(V), and for a moment the dependencies on one entity |
| Result | O(P + V log V) | O(P) |

P can be much larger than V. In a chain of 2,000 programs that call each other, the paths contain two million identifiers together. This is the price of a result in which every item has its complete path. [`TestPerformanceSearch`](testing.md#performance) finds a search that grows faster than the project; the benchmarks measure the search and the result separately.
