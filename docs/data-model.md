# Data Model

This document defines the entities of an analysis result and their JSON format. The components that create them are described in [Architecture](architecture.md).

## Conventions

- Field names are `camelCase`. Enum values are `UPPER_CASE`.
- **Required** means that the value cannot be `null`. Optional fields are always present in JSON and are `null` when there is no value.
- Paths are relative to the project root and use `/` on every platform.
- Line numbers start at 1. Ranges include both ends.
- `name` holds the normalized name. RPGLE names and ordinary SQL names are case-insensitive and are stored in upper case. Delimited SQL names keep their case.

### Identifiers

An identifier is a type prefix followed by a key.

| Entity | Format | Example |
|---|---|---|
| SourceFile | `file:<path>` | `file:copybooks/invoice.rpgleinc` |
| Program | `program:<NAME>` | `program:ORDER` |
| Procedure | `procedure:<owner key>.<NAME>` | `procedure:ORDER.NOTIFYCUSTOMER` |
| Variable | `variable:<owner key>.<NAME>` | `variable:ORDER.NOTIFYCUSTOMER.NAME` |
| DatabaseTable | `table:[<SCHEMA>.]<NAME>` | `table:CUSTOMERS` |
| DatabaseColumn | `column:<table key>.<NAME>` | `column:CUSTOMERS.CUSTOMER_ID` |
| Dependency | `dep:<number>` | `dep:1` |
| Diagnostic | `diag:<number>` | `diag:1` |

The owner key is the owner's identifier without its prefix. Rules for special cases:

- **Several programs with the same name:** all of them get their path as a suffix, for example `program:ORDER@liba/order.rpgle`.
- **Procedure whose source is not in the project:** `procedure:<external name>`, without an owner.
- **Dependencies and diagnostics** are numbered after sorting, so their numbers are only meaningful within one report.

Identifiers are opaque to consumers. Use entity fields instead of splitting an identifier.

## Relationships

```mermaid
erDiagram
    AnalysisResult ||--|| Project : describes
    AnalysisResult ||--o{ Dependency : contains
    AnalysisResult ||--o{ Diagnostic : contains
    Project ||--o{ SourceFile : contains
    SourceFile |o--o{ Program : defines
    Program |o--o{ Procedure : owns
    Program |o--o{ Variable : owns
    Procedure |o--o{ Variable : owns
    DatabaseTable ||--o{ DatabaseColumn : has
    Dependency ||--|| SourceLocation : "is proven by"
    Diagnostic |o--o| SourceLocation : "points to"
```

A copybook can also own procedures and variables; those links are left out of the diagram. The source and target of a `Dependency` can be entities of different types, as listed under [allowed dependencies](#dependency).

## Entities

The JSON examples below describe one small project with two files. [AnalysisResult](#analysisresult) shows the complete report for it.

`ORDER.sqlrpgle`:

```text
 1  **FREE
 2  ctl-opt dftactgrp(*no) actgrp(*new);
 3
 4  /copy copybooks/invoice.rpgleinc
 5
 6  dcl-pi *n;
 7    customerId int(10) const;
 8  end-pi;
 9
10  dcl-s customerName varchar(50);
11
12  *inlr = *on;
13
14  // Look up the customer.
15  exec sql
16    select NAME into :customerName
17      from CUSTOMERS
18      where CUSTOMER_ID = :customerId;
19
20  notifyCustomer(customerName);
21  return;
22
23  dcl-proc notifyCustomer;
24    dcl-pi *n;
25      name varchar(50) const;
26    end-pi;
27
28    printInvoice(name);
29  end-proc;
```

`copybooks/invoice.rpgleinc`:

```text
 1  **FREE
 2  dcl-pr printInvoice extpgm('INVOICE');
 3    customerName varchar(50) const;
 4  end-pr;
```

### Project

The analyzed project.

| Field | Type | Required | Description |
|---|---|---|---|
| `name` | string | yes | Name of the root directory unless set by the user |

Relations: contains all other entities of the report. The root path is not stored, because it would make reports differ between machines.

```json
{
  "name": "order-demo"
}
```

### SourceFile

A file in a recognized language, whether or not it could be parsed.

| Field | Type | Required | Description |
|---|---|---|---|
| `id` | string | yes | Identifier |
| `path` | string | yes | Path relative to the project root |
| `language` | enum | yes | `RPGLE`, `RPG`, `COBOL`, `CL`, `DDS`, `SQL` |
| `role` | enum | no | `PROGRAM_SOURCE` or `COPYBOOK`; `null` if the file was not parsed |
| `status` | enum | yes | See below |
| `sha256` | string | no | Hash of the raw bytes; `null` if the file could not be read |

| Status | Meaning |
|---|---|
| `PARSED` | Everything was recognized |
| `PARTIAL` | Some statements were skipped, with diagnostics |
| `FAILED` | The file could not be read or decoded, or the parser failed |
| `SKIPPED` | The language or source format is not supported |

A file is a `COPYBOOK` if its extension is `.rpgleinc` or if another file includes it. Any other parsed file is a `PROGRAM_SOURCE`.

Relations: a `PROGRAM_SOURCE` defines one `Program`. A `COPYBOOK` can own procedures and variables.

```json
{
  "id": "file:ORDER.sqlrpgle",
  "path": "ORDER.sqlrpgle",
  "language": "RPGLE",
  "role": "PROGRAM_SOURCE",
  "status": "PARSED",
  "sha256": "2e3889112e70ecc12a4b4a94c66e7ef0a44b6d6c7bfdd49c3b961860af18794e"
}
```

### SourceLocation

A range of lines in a file. It is embedded in other entities and has no identifier.

| Field | Type | Required | Description |
|---|---|---|---|
| `file` | string | yes | Equal to the `path` of a `SourceFile` |
| `startLine` | integer | yes | First line |
| `endLine` | integer | yes | Last line, not less than `startLine` |

Relations: always refers to the physical file that contains the code. Code in a copybook is located in the copybook, not in the program that includes it.

```json
{
  "file": "ORDER.sqlrpgle",
  "startLine": 15,
  "endLine": 18
}
```

### Program

A program that is defined in the project or called from it.

| Field | Type | Required | Description |
|---|---|---|---|
| `id` | string | yes | Identifier |
| `name` | string | yes | For project files, the file name up to the first dot |
| `external` | boolean | yes | `true` if the source is not in the project |
| `fileId` | string | no | Defining `SourceFile`; `null` if external |

Relations: defined by a `SourceFile`; owns procedures and variables. Module sources (`ctl-opt nomain`) are also represented as programs, because the source does not say how modules are bound together.

```json
{
  "id": "program:ORDER",
  "name": "ORDER",
  "external": false,
  "fileId": "file:ORDER.sqlrpgle"
}
```

### Procedure

A procedure that is defined in the project or called from it.

| Field | Type | Required | Description |
|---|---|---|---|
| `id` | string | yes | Identifier |
| `name` | string | yes | Procedure name |
| `external` | boolean | yes | `true` if the source is not in the project |
| `ownerId` | string | no | Owning `Program` or copybook `SourceFile`; `null` if external |
| `externalName` | string | no | Name visible to other modules; `null` if not exported |
| `location` | SourceLocation | no | From `dcl-proc` to `end-proc`; `null` if external |

Relations: owned by a program or copybook; owns local variables. `externalName` is compared case-sensitively.

```json
{
  "id": "procedure:ORDER.NOTIFYCUSTOMER",
  "name": "NOTIFYCUSTOMER",
  "external": false,
  "ownerId": "program:ORDER",
  "externalName": null,
  "location": {
    "file": "ORDER.sqlrpgle",
    "startLine": 23,
    "endLine": 29
  }
}
```

### Variable

A declared variable, constant or parameter.

| Field | Type | Required | Description |
|---|---|---|---|
| `id` | string | yes | Identifier |
| `name` | string | yes | Variable name |
| `kind` | enum | yes | `VARIABLE`, `CONSTANT`, `DATA_STRUCTURE`, `SUBFIELD`, `PARAMETER` |
| `dataType` | string | no | Type as written in the source; `null` if the declaration has none |
| `ownerId` | string | yes | Owning `Program`, `Procedure`, copybook `SourceFile` or, for a subfield, `Variable` |
| `location` | SourceLocation | yes | Declaration |

Relations: owned by the scope that declares it. Parameters of prototypes are not variables. In the MVP variables are an inventory only: their uses in expressions are not tracked.

```json
{
  "id": "variable:ORDER.CUSTOMERNAME",
  "name": "CUSTOMERNAME",
  "kind": "VARIABLE",
  "dataType": "varchar(50)",
  "ownerId": "program:ORDER",
  "location": {
    "file": "ORDER.sqlrpgle",
    "startLine": 10,
    "endLine": 10
  }
}
```

### DatabaseTable

A table or view used by the code.

| Field | Type | Required | Description |
|---|---|---|---|
| `id` | string | yes | Identifier |
| `name` | string | yes | Table name |
| `schema` | string | no | Schema or library; `null` if the code does not qualify the name |

Relations: has columns. Tables are derived from references in the code, because table definitions are not parsed in the MVP.

```json
{
  "id": "table:CUSTOMERS",
  "name": "CUSTOMERS",
  "schema": null
}
```

### DatabaseColumn

A column used by the code.

| Field | Type | Required | Description |
|---|---|---|---|
| `id` | string | yes | Identifier |
| `name` | string | yes | Column name |
| `tableId` | string | yes | Owning `DatabaseTable` |

Relations: belongs to one table. Only columns that the code names explicitly are known.

```json
{
  "id": "column:CUSTOMERS.CUSTOMER_ID",
  "name": "CUSTOMER_ID",
  "tableId": "table:CUSTOMERS"
}
```

### Dependency

One place in the code where the source entity depends on the target entity.

| Field | Type | Required | Description |
|---|---|---|---|
| `id` | string | yes | Identifier |
| `source` | string | yes | Entity that contains the code |
| `target` | string | yes | Entity it depends on |
| `type` | enum | yes | See below |
| `resolution` | enum | yes | `EXACT` if only one target fits, `AMBIGUOUS` if this is one of several candidates |
| `allColumns` | boolean | yes | `true` if a table dependency may involve columns that are not named in the code, such as `SELECT *` |
| `evidence` | SourceLocation | yes | The whole statement that creates the dependency |

| Type | Allowed targets | Created by |
|---|---|---|
| `CALLS` | Program, Procedure | Call of a program or procedure |
| `READS` | DatabaseTable, DatabaseColumn | `SELECT`, including inside a cursor or `INSERT`; columns in the select list or on the right side of `SET` |
| `WRITES` | DatabaseTable, DatabaseColumn | `INSERT` and its column list |
| `UPDATES` | DatabaseTable, DatabaseColumn | `UPDATE` and the columns assigned in `SET` |
| `DELETES` | DatabaseTable | `DELETE` |
| `REFERENCES` | DatabaseTable, DatabaseColumn | Use without data access: columns in `WHERE`, `ON`, `GROUP BY`, `HAVING` or `ORDER BY`; a data structure declared with `extname` |
| `INCLUDES` | SourceFile | `/copy`, `/include`, `EXEC SQL INCLUDE` |

Relations and rules:

- The source is the innermost entity that contains the code: the procedure, otherwise the program, otherwise the copybook file.
- The combination of `source`, `type`, `target` and `evidence` is unique. Two identical calls on one line are one dependency.
- `allColumns` is `true` for `SELECT *`, for `INSERT` without a column list and for `extname`. It is always `false` for targets other than tables.
- A dependency without a known target is not created. It becomes a [diagnostic](#diagnostic) instead.

```json
{
  "id": "dep:5",
  "source": "program:ORDER",
  "target": "table:CUSTOMERS",
  "type": "READS",
  "resolution": "EXACT",
  "allColumns": false,
  "evidence": {
    "file": "ORDER.sqlrpgle",
    "startLine": 15,
    "endLine": 18
  }
}
```

### Diagnostic

An error, warning or note about the analyzed code.

| Field | Type | Required | Description |
|---|---|---|---|
| `id` | string | yes | Identifier |
| `severity` | enum | yes | `ERROR`, `WARNING`, `INFO` |
| `code` | enum | yes | See [diagnostic codes](#diagnostic-codes) |
| `message` | string | yes | Explanation in English |
| `mayHideDependencies` | boolean | yes | `true` if dependencies may be missing because of this problem |
| `fileId` | string | yes | `SourceFile` with the problem |
| `location` | SourceLocation | no | `null` if the problem concerns the whole file |

Relations: refers to a source file and, if possible, to a place in it.

```json
{
  "id": "diag:1",
  "severity": "WARNING",
  "code": "UNKNOWN_PROGRAM",
  "message": "Program INVOICE is called, but its source is not in the project.",
  "mayHideDependencies": true,
  "fileId": "file:ORDER.sqlrpgle",
  "location": {
    "file": "ORDER.sqlrpgle",
    "startLine": 28,
    "endLine": 28
  }
}
```

#### Diagnostic codes

| Code | Severity | May hide dependencies | Meaning |
|---|---|---|---|
| `UNREADABLE_FILE` | ERROR | yes | The file cannot be opened or read |
| `INVALID_ENCODING` | ERROR | yes | The file is not valid UTF-8 text |
| `PARSER_FAILURE` | ERROR | yes | The parser failed unexpectedly |
| `SYNTAX_ERROR` | ERROR | yes | A statement is malformed and was skipped |
| `UNSUPPORTED_LANGUAGE` | INFO | yes | There is no parser for this language |
| `UNSUPPORTED_FORMAT` | WARNING | yes | The RPG source is not fully free-form |
| `UNSUPPORTED_SYNTAX` | WARNING | yes | A statement is not supported and was skipped |
| `UNSUPPORTED_SQL` | WARNING | yes | An SQL statement is not supported and was skipped |
| `UNSUPPORTED_NATIVE_IO` | WARNING | yes | A file is declared with `dcl-f`; its record operations are not analyzed |
| `CONDITIONAL_COMPILATION` | INFO | no | Conditional directives are ignored and all branches are analyzed |
| `DUPLICATE_DECLARATION` | WARNING | yes | A name is declared twice in one scope; the first declaration is used |
| `CIRCULAR_INCLUDE` | WARNING | no | Files include each other |
| `UNRESOLVED_INCLUDE` | WARNING | yes | The included file is not in the project |
| `UNKNOWN_PROGRAM` | WARNING | yes | The called program is not in the project |
| `UNKNOWN_PROCEDURE` | WARNING | yes | The called procedure is not in the project |
| `UNKNOWN_SYMBOL` | WARNING | yes | A name used like a call is not declared anywhere |
| `DYNAMIC_CALL` | WARNING | yes | The called program or procedure is known only at run time |
| `DYNAMIC_SQL` | WARNING | yes | The SQL text is known only at run time |
| `AMBIGUOUS_REFERENCE` | WARNING | no | Several targets fit; all are reported |

### AnalysisResult

The root object of the JSON report.

| Field | Type | Required | Description |
|---|---|---|---|
| `schemaVersion` | string | yes | Version of this format |
| `analyzerVersion` | string | yes | Version of LegacyScope |
| `project` | Project | yes | Analyzed project |
| `files` | SourceFile[] | yes | |
| `programs` | Program[] | yes | |
| `procedures` | Procedure[] | yes | |
| `variables` | Variable[] | yes | |
| `tables` | DatabaseTable[] | yes | |
| `columns` | DatabaseColumn[] | yes | |
| `dependencies` | Dependency[] | yes | |
| `diagnostics` | Diagnostic[] | yes | |
| `impact` | ImpactResult | no | `null` if no impact target was given |

Lists can be empty but not `null`. Sort order, by Unicode code point for strings:

| List | Sorted by |
|---|---|
| Entities | `id` |
| Dependencies | `source`, `type`, `target`, then evidence `file`, `startLine`, `endLine` |
| Diagnostics | `fileId`, `startLine` (whole-file diagnostics first), `endLine`, `code`, `message` |

**ImpactResult** and **ImpactItem** are embedded in the report:

| ImpactResult field | Type | Required | Description |
|---|---|---|---|
| `target` | string | yes | Entity whose change is analyzed |
| `complete` | boolean | yes | `false` if any diagnostic in the report has `mayHideDependencies` |
| `items` | ImpactItem[] | yes | Affected entities sorted by `distance`, then `entityId` |

| ImpactItem field | Type | Required | Description |
|---|---|---|---|
| `entityId` | string | yes | Affected `Program`, `Procedure` or copybook `SourceFile` |
| `distance` | integer | yes | Number of dependencies in `path` |
| `path` | string[] | yes | `Dependency` identifiers leading from the target to the entity |

Complete report for the example project, with `column:CUSTOMERS.CUSTOMER_ID` as the impact target:

```json
{
  "schemaVersion": "1.0",
  "analyzerVersion": "0.1.0",
  "project": {
    "name": "order-demo"
  },
  "files": [
    {
      "id": "file:ORDER.sqlrpgle",
      "path": "ORDER.sqlrpgle",
      "language": "RPGLE",
      "role": "PROGRAM_SOURCE",
      "status": "PARSED",
      "sha256": "2e3889112e70ecc12a4b4a94c66e7ef0a44b6d6c7bfdd49c3b961860af18794e"
    },
    {
      "id": "file:copybooks/invoice.rpgleinc",
      "path": "copybooks/invoice.rpgleinc",
      "language": "RPGLE",
      "role": "COPYBOOK",
      "status": "PARSED",
      "sha256": "94deeb0f7f14ab810eb66a9e5a480a23a853f96fa08b3f66b733682ba37a8e8b"
    }
  ],
  "programs": [
    {
      "id": "program:INVOICE",
      "name": "INVOICE",
      "external": true,
      "fileId": null
    },
    {
      "id": "program:ORDER",
      "name": "ORDER",
      "external": false,
      "fileId": "file:ORDER.sqlrpgle"
    }
  ],
  "procedures": [
    {
      "id": "procedure:ORDER.NOTIFYCUSTOMER",
      "name": "NOTIFYCUSTOMER",
      "external": false,
      "ownerId": "program:ORDER",
      "externalName": null,
      "location": {
        "file": "ORDER.sqlrpgle",
        "startLine": 23,
        "endLine": 29
      }
    }
  ],
  "variables": [
    {
      "id": "variable:ORDER.CUSTOMERID",
      "name": "CUSTOMERID",
      "kind": "PARAMETER",
      "dataType": "int(10)",
      "ownerId": "program:ORDER",
      "location": {
        "file": "ORDER.sqlrpgle",
        "startLine": 7,
        "endLine": 7
      }
    },
    {
      "id": "variable:ORDER.CUSTOMERNAME",
      "name": "CUSTOMERNAME",
      "kind": "VARIABLE",
      "dataType": "varchar(50)",
      "ownerId": "program:ORDER",
      "location": {
        "file": "ORDER.sqlrpgle",
        "startLine": 10,
        "endLine": 10
      }
    },
    {
      "id": "variable:ORDER.NOTIFYCUSTOMER.NAME",
      "name": "NAME",
      "kind": "PARAMETER",
      "dataType": "varchar(50)",
      "ownerId": "procedure:ORDER.NOTIFYCUSTOMER",
      "location": {
        "file": "ORDER.sqlrpgle",
        "startLine": 25,
        "endLine": 25
      }
    }
  ],
  "tables": [
    {
      "id": "table:CUSTOMERS",
      "name": "CUSTOMERS",
      "schema": null
    }
  ],
  "columns": [
    {
      "id": "column:CUSTOMERS.CUSTOMER_ID",
      "name": "CUSTOMER_ID",
      "tableId": "table:CUSTOMERS"
    },
    {
      "id": "column:CUSTOMERS.NAME",
      "name": "NAME",
      "tableId": "table:CUSTOMERS"
    }
  ],
  "dependencies": [
    {
      "id": "dep:1",
      "source": "procedure:ORDER.NOTIFYCUSTOMER",
      "target": "program:INVOICE",
      "type": "CALLS",
      "resolution": "EXACT",
      "allColumns": false,
      "evidence": {
        "file": "ORDER.sqlrpgle",
        "startLine": 28,
        "endLine": 28
      }
    },
    {
      "id": "dep:2",
      "source": "program:ORDER",
      "target": "procedure:ORDER.NOTIFYCUSTOMER",
      "type": "CALLS",
      "resolution": "EXACT",
      "allColumns": false,
      "evidence": {
        "file": "ORDER.sqlrpgle",
        "startLine": 20,
        "endLine": 20
      }
    },
    {
      "id": "dep:3",
      "source": "program:ORDER",
      "target": "file:copybooks/invoice.rpgleinc",
      "type": "INCLUDES",
      "resolution": "EXACT",
      "allColumns": false,
      "evidence": {
        "file": "ORDER.sqlrpgle",
        "startLine": 4,
        "endLine": 4
      }
    },
    {
      "id": "dep:4",
      "source": "program:ORDER",
      "target": "column:CUSTOMERS.NAME",
      "type": "READS",
      "resolution": "EXACT",
      "allColumns": false,
      "evidence": {
        "file": "ORDER.sqlrpgle",
        "startLine": 15,
        "endLine": 18
      }
    },
    {
      "id": "dep:5",
      "source": "program:ORDER",
      "target": "table:CUSTOMERS",
      "type": "READS",
      "resolution": "EXACT",
      "allColumns": false,
      "evidence": {
        "file": "ORDER.sqlrpgle",
        "startLine": 15,
        "endLine": 18
      }
    },
    {
      "id": "dep:6",
      "source": "program:ORDER",
      "target": "column:CUSTOMERS.CUSTOMER_ID",
      "type": "REFERENCES",
      "resolution": "EXACT",
      "allColumns": false,
      "evidence": {
        "file": "ORDER.sqlrpgle",
        "startLine": 15,
        "endLine": 18
      }
    }
  ],
  "diagnostics": [
    {
      "id": "diag:1",
      "severity": "WARNING",
      "code": "UNKNOWN_PROGRAM",
      "message": "Program INVOICE is called, but its source is not in the project.",
      "mayHideDependencies": true,
      "fileId": "file:ORDER.sqlrpgle",
      "location": {
        "file": "ORDER.sqlrpgle",
        "startLine": 28,
        "endLine": 28
      }
    }
  ],
  "impact": {
    "target": "column:CUSTOMERS.CUSTOMER_ID",
    "complete": false,
    "items": [
      {
        "entityId": "program:ORDER",
        "distance": 1,
        "path": [
          "dep:6"
        ]
      }
    ]
  }
}
```

`complete` is `false` because the source of `INVOICE` is not available: it may use the column too.

## Intermediate representation

Parsers produce these types and only the Symbol Resolver reads them. They are internal and can change without a new `schemaVersion`.

**ParsedUnit** is the result of parsing one file:

| Field | Type | Description |
|---|---|---|
| `path` | string | Parsed file |
| `declarations` | Declaration[] | Procedures, prototypes and variables |
| `references` | Reference[] | Everything that may become a dependency |
| `diagnostics` | Diagnostic[] | Problems found while parsing, not yet numbered |

**Declaration:**

| Field | Type | Description |
|---|---|---|
| `kind` | enum | `PROCEDURE`, `PROTOTYPE`, `VARIABLE` |
| `name` | string | Normalized name |
| `scope` | string[] | Names of the enclosing declarations; empty at file level |
| `location` | SourceLocation | Declaration |
| `variableKind`, `dataType` | enum, string | Variables only |
| `value` | string or null | Literal value of a constant |
| `linkage` | enum or null | `PROGRAM` or `PROCEDURE` for prototypes; `PROCEDURE` for exported procedures |
| `linkageName` | NameExpression or null | External name |

**Reference:**

| Field | Type | Description |
|---|---|---|
| `type` | DependencyType | Type of the dependency to create |
| `scope` | string[] | Names of the enclosing declarations |
| `location` | SourceLocation | Whole statement; becomes the evidence |
| `name` | NameExpression | Referenced name |
| `targetKind` | enum | `CALLABLE`, `TABLE`, `COLUMN`, `FILE` |
| `candidateTables` | string[] | Columns only: tables in the statement that may own the column |
| `pathPatterns` | string[] | Includes only: file patterns in order of preference |
| `allColumns` | boolean | Tables only |

**NameExpression** is either a literal name or the name of a variable or constant that holds it:

| Field | Type | Description |
|---|---|---|
| `kind` | enum | `LITERAL` or `SYMBOL` |
| `text` | string | The name |
