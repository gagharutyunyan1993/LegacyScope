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
| Program, if several have the same name | `program:<NAME>@<path>` | `program:ORDER@liba/order.rpgle` |
| Procedure | `procedure:<owner><NAME>` | `procedure:ORDER.NOTIFYCUSTOMER` |
| Procedure, external | `procedure:<external name>` | `procedure:sendInvoiceMail` |
| Variable | `variable:<owner><NAME>` | `variable:ORDER.NOTIFYCUSTOMER.NAME` |
| DatabaseTable | `table:[<SCHEMA>.]<NAME>` | `table:CUSTOMERS` |
| DatabaseColumn | `column:[<SCHEMA>.]<TABLE>.<NAME>` | `column:CUSTOMERS.CUSTOMER_ID` |
| Dependency | `dep:<number>` | `dep:1` |
| Diagnostic | `diag:<number>` | `diag:1` |

`<owner>` depends on the owning entity:

| Owner | `<owner>` | Example |
|---|---|---|
| Program | Key of the program, then `.` | `procedure:ORDER.CALC` |
| Program with a path in its key | Key of the program, then `:` | `procedure:ORDER@liba/order.rpgle:CALC` |
| Copybook | `@<path>:` | `procedure:@copybooks/tax.rpgleinc:CALC` |
| Procedure or variable | Key of the owner, then `.` | `variable:ORDER.CALC.TOTAL` |

**Escaping.** Each name and path is escaped before it becomes part of an identifier. An escaped character is written as `%` and two upper-case hexadecimal digits.

| Character | Escaped as | In names | In paths |
|---|---|---|---|
| `%` | `%25` | yes | yes |
| `:` | `%3A` | yes | yes |
| `@` | `%40` | yes | yes |
| `.` | `%2E` | yes | no |
| Control characters U+0000–U+001F and U+007F | `%00`–`%1F`, `%7F` | yes | yes |

All other characters, including spaces and non-ASCII letters, are preserved. Only identifiers are escaped: fields such as `name`, `schema` and `path` hold the original value.

After escaping, `.`, `:` and `@` can only be separators, except for a `.` inside a path. A path always follows `file:` or `@` and ends at the next `:` or at the end of the identifier, so every identifier can be read in only one way.

| Entities that could collide | Identifiers |
|---|---|
| Table `ORDERS` in schema `SALES` | `table:SALES.ORDERS` |
| Table `"SALES.ORDERS"` without a schema | `table:SALES%2EORDERS` |
| | |
| Column `ID` of table `SALES.ORDERS` | `column:SALES.ORDERS.ID` |
| Column `"ORDERS.ID"` of table `SALES` | `column:SALES.ORDERS%2EID` |
| | |
| Variable `X` in procedure `RPGLE` of program `ORDER` | `variable:ORDER.RPGLE.X` |
| Variable `X` in copybook `ORDER.RPGLE` | `variable:@ORDER.RPGLE:X` |
| | |
| Table `"A.B"` | `table:A%2EB` |
| Table `"A%2EB"` | `table:A%252EB` |
| | |
| Program `ORDER` in `liba/order.rpgle` | `program:ORDER@liba/order.rpgle` |
| Program `ORDER` in `libb/order.rpgle` | `program:ORDER@libb/order.rpgle` |

**Guarantees:**

- **Unique.** Escaping separates different names. Programs that share a name all get a path. Within one scope a name belongs to one declaration of any kind; a second one is dropped with `DUPLICATE_DECLARATION`.
- **Deterministic and independent of scan order.** Entity identifiers use only names and paths, never counters. Dependencies and diagnostics are numbered after sorting, by the [Symbol Resolver](symbol-resolver.md#order-and-numbers).
- **Stable.** Repeated analysis of the same project gives the same identifiers. Changing the project can change them: a second program `ORDER` adds a path to the first one, and dependency and diagnostic numbers are only meaningful within one report.

Identifiers are opaque to consumers. Use entity fields instead of splitting an identifier.

### JSON format

The report has one canonical form. How it is written is described in [JSON Report](json-report.md).

| Property | Rule |
|---|---|
| Key order | As in the field tables of this document |
| Indentation | 2 spaces per level; every object field and array element on its own line |
| Separators | `,` at the end of the line; `: ` between key and value |
| Empty arrays | `[]` |
| Line breaks | LF on every platform, including on standard output |
| End of file | Exactly one LF |
| Encoding | UTF-8 without a byte order mark. Text that is not valid UTF-8 is an error |
| Escaped characters | Only `"`, `\` and U+0000–U+001F. `\b`, `\f`, `\n`, `\r` and `\t` use the short form, the others `\u` and four lower-case hexadecimal digits |
| All other characters | Written as they are, including `/` and non-ASCII characters |
| Numbers | Integers only |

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

The JSON examples below use a small project with two source files. [AnalysisResult](#analysisresult) shows the complete report for it.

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
| `name` | string | no | Name given with `--name`; `null` if not given |

Relations: contains all other entities of the report. The path and name of the root directory are not stored, because they would make reports [differ between machines](analysis-pipeline.md#determinism).

```json
{
  "name": "order-demo"
}
```

### SourceFile

A file in a recognized language, including files that could not be parsed.

| Field | Type | Required | Description |
|---|---|---|---|
| `id` | string | yes | Identifier |
| `path` | string | yes | Path relative to the project root |
| `language` | enum | yes | `RPGLE`, `RPG`, `COBOL`, `CL`, `DDS`, `SQL` |
| `role` | enum | no | `PROGRAM_SOURCE` or `COPYBOOK`; `null` if unknown. See below |
| `status` | enum | yes | See below |
| `sha256` | string | no | Hash of the raw bytes, in lower-case hexadecimal; `null` if the file was not read |

| Status | Meaning |
|---|---|
| `PARSED` | Every statement was recognized. Names can still be unresolved or dynamic |
| `PARTIAL` | The file has at least one `SYNTAX_ERROR`, `UNSUPPORTED_SYNTAX`, `UNSUPPORTED_SQL` or `UNSUPPORTED_NATIVE_IO`, whether the parser or the [resolver](symbol-resolver.md#final-status) reports it. No other code changes the status |
| `FAILED` | The file could not be read or decoded, or the parser failed |
| `SKIPPED` | The language or source format is not supported |

The role is set by the first rule that applies:

1. `COPYBOOK` if the extension is `.rpgleinc` or an analyzed file includes this one, whatever the status. Include directives in skipped programs do not count. The exact procedure is in [Analysis pipeline: stage 6](analysis-pipeline.md#6-resolve-references).
2. `PROGRAM_SOURCE` if the status is `PARSED` or `PARTIAL`.
3. `null` otherwise.

Relations: a `PROGRAM_SOURCE` defines one `Program`. A `COPYBOOK` can own procedures and variables, and can be the target of `INCLUDES` even if it was not parsed.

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

A program defined in the project or called by its code.

| Field | Type | Required | Description |
|---|---|---|---|
| `id` | string | yes | Identifier |
| `name` | string | yes | For project files, the file name up to the first dot |
| `external` | boolean | yes | `true` if no analyzed file defines the program |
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

A procedure defined in the project or called by its code.

| Field | Type | Required | Description |
|---|---|---|---|
| `id` | string | yes | Identifier |
| `name` | string | yes | Procedure name; for external procedures the external name, with its case |
| `external` | boolean | yes | `true` if no analyzed file defines the procedure |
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
| `dataType` | string | no | Type keyword as written in the source, without other keywords such as `inz` or `dim`; `null` if the declaration has none, also for a [predefined subfield](rpgle-parser.md#declarations) such as `code *status`, whose type is not determined |
| `ownerId` | string | yes | Owning `Program`, `Procedure`, copybook `SourceFile` or, for a subfield, `Variable` |
| `location` | SourceLocation | yes | Declaration |

Relations: owned by the scope that declares it. Parameters of prototypes are not variables. An unnamed data structure (`dcl-ds *n`) is not a variable either; its subfields belong to the enclosing scope. Subfields and parameters in a [copybook without their structure or interface](symbol-resolver.md#places-of-files) belong to the source file of the copybook. In the MVP variables are an inventory only: their uses in expressions are not tracked.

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

Relations: has columns. Tables are derived from references in SQL, `extname`, `ext` and `dcl-f`, because table definitions are not parsed in the MVP.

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
| `evidence` | SourceLocation | yes | The whole statement that creates the dependency, up to its semicolon. For a block such as `dcl-ds`, only its first statement |

| Type | Allowed targets | Created by |
|---|---|---|
| `CALLS` | Program, Procedure | Call of a program or procedure |
| `READS` | DatabaseTable, DatabaseColumn | Tables: `SELECT`, including inside a cursor or `INSERT`. Columns: use in the select list or on the right side of `SET` |
| `WRITES` | DatabaseTable, DatabaseColumn | `INSERT` and its column list |
| `UPDATES` | DatabaseTable, DatabaseColumn | `UPDATE` and the columns assigned in `SET` |
| `DELETES` | DatabaseTable | `DELETE` |
| `REFERENCES` | DatabaseTable, DatabaseColumn | Use without data access: columns in `WHERE`, `ON`, `GROUP BY`, `HAVING`, `ORDER BY` or `FOR UPDATE OF`; a data structure declared with `extname` or `ext`; a [native file](analysis-pipeline.md#native-files) declared with `dcl-f` |
| `INCLUDES` | SourceFile | `/copy`, `/include`, `EXEC SQL INCLUDE` |

Relations and rules:

- The source is the innermost entity that contains the code: the procedure, otherwise the program, otherwise the copybook file. This also applies to `INCLUDES`. If the name of a procedure cannot be read, its includes belong to the program or the copybook file.
- The evidence is in the file that contains the code of the source: the file of the program, or the copybook. For a procedure, this is the file of its owner.
- The combination of `source`, `type`, `target` and `evidence` is unique. Two identical calls on one line are one dependency.
- `allColumns` is `true` for `SELECT *`, for `INSERT` without a column list, for `UPDATE ... SET ROW`, for `extname` and `ext`, and for `dcl-f`. It is always `false` for targets other than tables.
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

Relations: refers to a source file and, if possible, to a place in it. A problem that occurs in several places is reported for each of them, for example for every call of an unknown program. Diagnostics that are equal in all fields except `id` are reported once.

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
| `INVALID_ENCODING` | ERROR | yes | The file is not valid UTF-8 text or contains a NUL byte |
| `PARSER_FAILURE` | ERROR | yes | The parser failed unexpectedly |
| `SYNTAX_ERROR` | ERROR | yes | A statement is malformed and was skipped, a procedure has no `end-proc`, a file is included [where its statements cannot stand](symbol-resolver.md#places-of-files), or a constant [would hide a procedure or prototype](symbol-resolver.md#constants-that-can-be-calls) |
| `UNSUPPORTED_LANGUAGE` | INFO | yes | There is no parser for this language |
| `UNSUPPORTED_FORMAT` | WARNING | yes | The program source is not fully free-form |
| `UNSUPPORTED_SYNTAX` | WARNING | yes | A statement is not supported and was skipped, the name of a program, procedure or file in it has a form that is not supported, or it [passes a procedure or program on](rpgle-parser.md#indirect-calls), so that something else can call it. In the last case the rest of the statement is still analyzed |
| `UNSUPPORTED_SQL` | WARNING | yes | An SQL statement is not supported and was skipped |
| `UNSUPPORTED_NATIVE_IO` | WARNING | yes | A database file is declared with `dcl-f`; its record operations are not analyzed |
| `CONDITIONAL_COMPILATION` | INFO | no | Conditional directives are ignored and all branches are analyzed |
| `DUPLICATE_DECLARATION` | WARNING | yes | A name is declared twice in one scope; the first declaration is used. Files in [conditional branches](symbol-resolver.md#files-in-conditional-branches) have a rule of their own |
| `CIRCULAR_INCLUDE` | WARNING | no | Files include each other |
| `UNRESOLVED_INCLUDE` | WARNING | yes | No recognized file matches the include directive |
| `UNKNOWN_PROGRAM` | WARNING | yes | No analyzed file defines the called program |
| `UNKNOWN_PROCEDURE` | WARNING | yes | No analyzed file defines the called procedure |
| `UNKNOWN_SYMBOL` | WARNING | yes | No declaration is visible of a name that is used like a call or that should contain the name of a program, procedure or file |
| `DYNAMIC_CALL` | WARNING | yes | The called program or procedure is known only at run time |
| `DYNAMIC_FILE` | WARNING | yes | The name of a file in `dcl-f` or `extname` is in a variable, so it is known only at run time |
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
| `target` | string | yes | Identifier of the changed entity. A column can be [missing from `columns`](impact-analysis.md#all-columns) |
| `complete` | boolean | yes | `false` if any diagnostic in the report has `mayHideDependencies` |
| `items` | ImpactItem[] | yes | Affected entities sorted by `distance`, then `entityId` |

| ImpactItem field | Type | Required | Description |
|---|---|---|---|
| `entityId` | string | yes | Affected `Program`, `Procedure` or copybook `SourceFile` |
| `distance` | integer | yes | Number of dependencies in `path` |
| `path` | string[] | yes | `Dependency` identifiers leading from the target to the entity; how the path is [chosen](impact-analysis.md#choice-of-the-path) |

Complete report for the example project, named `order-demo`, with `column:CUSTOMERS.CUSTOMER_ID` as the impact target:

```json
{
  "schemaVersion": "1.0",
  "analyzerVersion": "0.2.0-dev",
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

Parsers produce these types for the Symbol Resolver. They are internal and can change without a new `schemaVersion`.

**ParsedUnit** is the result of parsing one file:

| Field | Type | Description |
|---|---|---|
| `path` | string | Parsed file |
| `declarations` | Declaration[] | Procedures, prototypes and variables |
| `references` | Reference[] | Everything that may become a dependency, in the order of the names in the source |
| `diagnostics` | Diagnostic[] | Problems found while parsing, not yet numbered |
| `copybookOnly` | boolean | `true` if the source format is supported only for copybooks |
| `asSubfields`, `asParameters`, `asConstants` | ParsedUnit or null | What the text means if another file includes it inside a data structure, inside a procedure interface or prototype, or inside an enumeration. `null` if it means the same there. All of them contain the same includes in the same order. See [files inside declarations](rpgle-parser.md#files-inside-declarations) |
| `outside` | SourceLocation or null | First statement that cannot stand inside another declaration. `null` if there is none, or if conditional directives decide which statements count |
| `nested` | SourceLocation or null | First data structure outside of all declarations. If another file includes this one in a data structure, that one [must be able to contain others](rpgle-parser.md#scopes). `null` if there is none, or in the same case as `outside` |
| `structures` | Structure[] | The readable data structures outside of procedures, in the order of the source. With them, the resolver finds those that are [nested too deep](symbol-resolver.md#nesting-across-files) together with the declarations around the text |
| `branches` | Branch[] | The parts of the file between conditional directives, such as what follows an `/if` or `/else`, numbered from 1 in the order in which they start. See [conditional branches](rpgle-parser.md#conditional-branches) |

**Branch** is a part of a file that only counts under some condition. The branches of a block, from its `/if` to its `/endif`, exclude each other:

| Field | Type | Description |
|---|---|---|
| `last` | integer | Number of the last branch inside, or of the branch itself. Branch `n` contains the branches `n` to `last` |
| `around` | integer | Number of the branch around the block. 0 is the file outside of all branches |
| `block` | integer | Number of the first branch of the block |
| `alternatives` | integer | Number of branches in the block if it has an `/else`, so that one of them always counts. Otherwise 0 |

If the directives of a file do not fit together, every part between two of them is a branch and a block of its own, with `around` and `alternatives` 0.

**Structure** is the place of a data structure:

| Field | Type | Description |
|---|---|---|
| `location` | SourceLocation | Its first statement |
| `depth` | integer | 1 for the outermost of the file, 2 for one inside it, and so on. 31 for the first one that is [too deep](rpgle-parser.md#scopes); what it contains is not listed |

**Declaration:**

| Field | Type | Description |
|---|---|---|
| `kind` | enum | `PROCEDURE`, `PROTOTYPE`, `VARIABLE`, `FILE`. A `FILE` is a `dcl-f` of any device. It has only a name, a scope, an owner, a location and a branch, and it never becomes an entity: the resolver needs it to find [duplicates](symbol-resolver.md#duplicate-declarations) |
| `name` | string | Normalized name |
| `scope` | string[] | Names of the enclosing declarations; empty at file level |
| `owner` | integer | Number of the innermost enclosing declaration in `declarations`, counted from 1; 0 at file level. It tells declarations with the same name apart |
| `depth` | integer | Data structures and subfields only, otherwise 0: number of data structures around it in this file. A data structure counts itself |
| `location` | SourceLocation | Declaration |
| `branch` | integer | Files only: number of the conditional branch in which the declaration starts, counted from 1. 0 outside of all branches and for all other kinds |
| `variableKind`, `dataType` | enum, string | Variables only |
| `qualified` | boolean | Data structures only: `true` if the subfields can only be used together with its name. Always `true` for a structure inside another one |
| `value` | NameExpression or null | Constants only: the text of a character literal, which can be empty. `null` for any other value |
| `mayBeCall` | boolean | Constants only: `true` if the statement can also be [a call after a damaged `dcl-c`](rpgle-parser.md#constants-with-a-value-in-parentheses). The [resolver](symbol-resolver.md#constants-that-can-be-calls) decides |
| `linkage` | enum or null | `PROGRAM` or `PROCEDURE` for prototypes; `PROCEDURE` for exported procedures |
| `linkageName` | NameExpression or null | External name |

**Reference:**

| Field | Type | Description |
|---|---|---|
| `type` | DependencyType | Type of the dependency to create |
| `scope` | string[] | Names of the enclosing declarations |
| `owner` | integer | Number of the enclosing procedure in `declarations`, counted from 1; 0 at file level or if `unknownOwner` is `true` |
| `unknownOwner` | boolean | Includes only: `true` if the directive is in a procedure whose name cannot be read. This tells it apart from a directive at file level |
| `unknownStructure` | boolean | Includes only: `true` if the innermost data structure around the directive has no readable name. It already has a diagnostic |
| `place` | enum | Includes only, otherwise empty: the innermost declaration around the directive, other than a procedure. See below |
| `depth` | integer | `extname`, `ext` and includes only, otherwise 0: number of data structures around it in this file, including the one with the `extname`. 31 for an include in a structure that is [too deep](rpgle-parser.md#scopes) |
| `declaration` | integer | `dcl-f`, `extname`, `ext` and includes only: number of the file or data structure that the reference belongs to, counted from 1. A structure without a name belongs to the one around it. 0 if there is none. If the declaration is a [duplicate](symbol-resolver.md#duplicate-declarations), a reference to a table does not count, and the names of an included file cannot be used |
| `isDeclaration` | boolean | Calls only: `true` if the statement has the form of a subfield or parameter, such as `total packed(11:2);`. It [does not prove a call](symbol-resolver.md#calls) |
| `location` | SourceLocation | Whole statement; becomes the evidence |
| `name` | NameExpression | Referenced name |
| `targetKind` | enum | `CALLABLE`, `TABLE`, `COLUMN`, `FILE` |
| `candidateTables` | NameExpression[] | Columns only: tables that [can own the column](analysis-pipeline.md#6-resolve-references) |
| `pathPatterns` | string[] | Includes only: file patterns in order of preference |
| `allColumns` | boolean | Tables only |

**Place** tells what a directive is inside of. The place decides what the included text means and where its names can be used:

| Value | The directive is |
|---|---|
| `CODE` | In none of the following: directly in the file or in a procedure |
| `STRUCTURE` | In a data structure whose subfields can also be used without its name |
| `QUALIFIED` | In a data structure whose subfields can only be used together with its name, or whose name cannot be read |
| `INTERFACE` | In a procedure interface (`dcl-pi`) |
| `PROTOTYPE` | In a prototype (`dcl-pr`) |
| `ENUMERATION` | In an enumeration (`dcl-enum`) |

**NameExpression** is either a literal name or the name of a variable or constant that holds it:

| Field | Type | Description |
|---|---|---|
| `kind` | enum | `LITERAL` or `SYMBOL` |
| `text` | string | The name |
| `qualifier` | string or null | Schema or library of a literal name; `null` if there is none or it is `*LIBL` |
