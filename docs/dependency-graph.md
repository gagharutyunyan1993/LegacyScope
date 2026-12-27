# Dependency Graph

This document defines the contract of the package `backend/internal/graph`. The graph answers two questions about every entity of a project: what does it depend on, and what depends on it? The impact analysis is built on the second one.

The graph is an index in memory. It is built from the result of the [Symbol Resolver](symbol-resolver.md#resolved-project), and it knows nothing about source code or languages. It adds, merges and drops no dependencies.

## Building

```go
func Build(input Input) (*Graph, error)
```

`Input` contains the files, programs, procedures, variables, tables, columns and dependencies of an [analysis result](data-model.md#analysisresult). Diagnostics are not part of it: only the impact analysis needs them. The package imports only `model`, so the pipeline fills in the input.

The order of the lists has no influence on the graph.

## Nodes

Every entity is a node with the identifier that it has in the data model.

| Kind | Entity |
|---|---|
| `FILE` | `SourceFile`, also if it is `FAILED` or `SKIPPED`. A copybook is the node of its file |
| `PROGRAM` | `Program`, also external ones |
| `PROCEDURE` | `Procedure`, also external ones |
| `VARIABLE` | `Variable` |
| `TABLE` | `DatabaseTable` |
| `COLUMN` | `DatabaseColumn` |

Entities without dependencies are nodes, too. Variables never have any, because their [uses are not tracked](data-model.md#variable).

A `Node` contains the identifier, the kind, the role of a file and whether the entity is external.

## Edges

Every dependency is exactly one edge from `source` to `target`, with all its fields. The direction is that of the dependency: if `ORDER` calls `INVOICE`, the edge starts at `ORDER`.

This is the graph of the example `11-order-demo`. Its four nodes without edges are left out: the source file of `ORDER` and three variables.

```mermaid
flowchart LR
    ORDER[Program ORDER]
    NOTIFY[Procedure NOTIFYCUSTOMER]
    INVOICE[External program INVOICE]
    COPY[Copybook invoice.rpgleinc]
    CUSTOMERS[(Table CUSTOMERS)]
    NAME[Column NAME]
    ID[Column CUSTOMER_ID]

    ORDER -->|CALLS dep:2| NOTIFY
    NOTIFY -->|CALLS dep:1| INVOICE
    ORDER -->|INCLUDES dep:3| COPY
    ORDER -->|READS dep:4| NAME
    ORDER -->|READS dep:5| CUSTOMERS
    ORDER -->|REFERENCES dep:6| ID
```

- **Parallel edges.** The same source can depend on the same target in several places. Each place is an edge with its own evidence.
- **Cycles** are valid, and so is a procedure that calls itself. Such an edge is both an incoming and an outgoing one of its node.
- **Ambiguous dependencies** are ordinary edges. Their `resolution` says that the target is one of several candidates.

## Ownership

Some entities belong to others. This is not a dependency, so it does not create an edge. It has its own indexes.

| Entity | Owner |
|---|---|
| Procedure of the project | Program or copybook |
| Column | Table |
| Variable | Program, copybook, procedure or, for a subfield, variable |
| File, program, table, external procedure | None |

## Queries

| Method | Result |
|---|---|
| `Node(id)` | The node |
| `Dependency(id)` | The dependency with its evidence |
| `Outgoing(id)` | What the entity depends on |
| `Incoming(id)` | What depends on the entity |
| `Owner(id)` | The owner of the entity |
| `Procedures(ownerID)` | The procedures of a program or copybook, sorted by identifier |
| `Columns(tableID)` | The known columns of a table, sorted by identifier |
| `NodeCount()`, `EdgeCount()` | The size of the graph |

`Outgoing` and `Incoming` are sorted by the number of the dependency, so `dep:9` comes before `dep:10`. The impact analysis relies on this order when it chooses between equally short paths.

Methods that return a list never return `nil`. The list of an unknown identifier is empty; `Node` tells whether an entity exists.

## Immutability

A graph never changes. It shares no data with its input, and all lists that it returns are copies. Several goroutines can use it at the same time.

## Errors

If the input contradicts itself or the [data model](data-model.md), `Build` returns an error and no graph. This is a mistake of the caller, never a problem of the analyzed project. The error names the entity or dependency and the reason; if there are several problems, it does not depend on the order of the input which one is reported.

| Part | Conditions |
|---|---|
| Identifiers | Not empty and unique among all entities. Identifiers of dependencies are unique and consist of `dep:` and a positive decimal number without leading zeros. Numbers can be missing and can have any size |
| Files | Paths are not empty and unique |
| Ownership | The owner exists and has a possible kind. A program of the project belongs to a file with the role `PROGRAM_SOURCE` that is `PARSED` or `PARTIAL`. External programs have no file, and external procedures have no owner. No variable contains itself |
| `source` | Exists and contains code of the project: a program or procedure that is not external, or a copybook that is `PARSED` or `PARTIAL`. Only such a copybook can own procedures and variables, too |
| `target` and `type` | The target exists, and its kind is [allowed for the type](data-model.md#dependency). The target of `INCLUDES` has the role `COPYBOOK`; it can be `FAILED` or `SKIPPED` |
| `allColumns` | Only for tables |
| `resolution` | `EXACT` or `AMBIGUOUS` |
| `evidence` | The path is that of the [file with the code of the source](#file-of-the-evidence), and 1 ≤ `startLine` ≤ `endLine` |

### File of the evidence

A dependency is proven only by the code of its source, so its evidence must be in the file that contains this code:

| Source | File |
|---|---|
| Program | The file in `fileId` |
| Procedure of a program | The file of this program |
| Copybook | The copybook itself |
| Procedure of a copybook | This copybook |

The file is found through the fields of the entities. The graph never reads a meaning into an identifier.

### What is not an error

An empty input is valid and gives an empty graph. That two dependencies have the same source, type, target and evidence is not checked, because the graph works with them as well; the resolver does not create such dependencies.

## Complexity

V is the number of entities, E the number of dependencies and k the size of the result.

| Operation | Time |
|---|---|
| `Build` | O((V + E) log(V + E)), because of the sorting |
| `Node`, `Dependency`, `Owner` | O(1) on average |
| `Outgoing`, `Incoming`, `Procedures`, `Columns` | O(k). If the entity cannot have such members, for example for the columns of a program, the answer is empty at once |

The graph needs O(V + E) memory. Each dependency is stored once; the indexes contain only positions in the list of dependencies. [`TestPerformanceBuild`](testing.md#performance) finds time that grows faster than the size, and the benchmarks measure up to 100,000 nodes and 500,000 edges.
