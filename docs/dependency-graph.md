# Dependency Graph

The `backend/internal/graph` package indexes both a project's dependencies and the entities that depend on them. Impact analysis uses incoming dependencies.

The graph is an in-memory index of the [Symbol Resolver](symbol-resolver.md#resolved-project) result. It is independent of source code and language rules and preserves all dependencies.

## Building

```go
func Build(input Input) (*Graph, error)
```

`Input` contains the files, programs, procedures, variables, tables, columns and dependencies of an [analysis result](data-model.md#analysisresult). Only impact analysis needs diagnostics. The package imports only `model` and receives its input from the pipeline.

The graph is independent of input list order.

## Nodes

Each entity becomes a node with the same identifier as in the data model.

| Kind | Entity |
|---|---|
| `FILE` | `SourceFile`, also if it is `FAILED` or `SKIPPED`. A copybook is the node of its file |
| `PROGRAM` | `Program`, also external ones |
| `PROCEDURE` | `Procedure`, also external ones |
| `VARIABLE` | `Variable` |
| `TABLE` | `DatabaseTable` |
| `COLUMN` | `DatabaseColumn` |

Entities without dependencies also become nodes. This includes all variables, whose [uses are not tracked](data-model.md#variable).

A `Node` contains the identifier, the kind, the role of a file and whether the entity is external.

## Edges

Each dependency is represented by one edge from `source` to `target`, with all its fields. If `ORDER` calls `INVOICE`, the edge points from `ORDER` to `INVOICE`.

The graph of `11-order-demo` below omits four isolated nodes (the source file of `ORDER` and three variables).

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
- **Cycles.** Cycles and self-calls are valid. A self-call appears among both the incoming and outgoing edges of its node.
- **Ambiguous dependencies** are ordinary edges. Their `resolution` says that the target is one of several candidates.

## Ownership

Ownership is recorded in separate indexes without creating dependency edges.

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

`Outgoing` and `Incoming` are sorted by numeric dependency ID, so `dep:9` comes before `dep:10`. The impact analysis relies on this order when it chooses between equally short paths.

Methods that return a list never return `nil`. An unknown identifier returns an empty list. Use `Node` to check whether an entity exists.

## Immutability

A graph is immutable and shares no data with its input. It returns copies of all lists and can be used concurrently.

## Errors

If the input is inconsistent or violates the [data model](data-model.md), `Build` returns a caller error without producing a graph. The error identifies the entity or dependency and the reason. If there are several errors, input order does not affect which error is reported.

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

Evidence for a dependency must come from the file that contains its source entity's code.

| Source | File |
|---|---|
| Program | The file in `fileId` |
| Procedure of a program | The file of this program |
| Copybook | The copybook itself |
| Procedure of a copybook | This copybook |

The graph identifies this file through entity fields and treats identifiers as opaque.

### What is not an error

Empty input produces an empty graph. The graph also accepts dependencies with the same source, type, target and evidence, although the resolver never creates duplicates of this kind.

## Complexity

Let V be the number of entities, E the number of dependencies and k the size of a query result.

| Operation | Time |
|---|---|
| `Build` | O((V + E) log(V + E)), because of the sorting |
| `Node`, `Dependency`, `Owner` | O(1) on average |
| `Outgoing`, `Incoming`, `Procedures`, `Columns` | O(k). If the entity cannot have such members, for example for the columns of a program, the answer is empty at once |

The graph needs O(V + E) memory. Each dependency is stored once, and the indexes hold its position in the dependency list. [`TestPerformanceBuild`](testing.md#performance) checks scaling. Benchmarks cover up to 100,000 nodes and 500,000 edges.
