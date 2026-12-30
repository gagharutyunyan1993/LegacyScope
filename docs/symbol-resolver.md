# Symbol Resolver

The `internal/resolver` package resolves names across a project's parsed files. It implements [stage 6](analysis-pipeline.md#6-resolve-references) of the analysis.

`Resolve` is the entry point for the pipeline. It carries out these steps and [merges their results](#resolved-project):

| Step | Task |
|---|---|
| `ResolveIncludes` | Includes and roles of files, described first |
| `BuildEntities` | [Programs, procedures, variables](#entities) and the symbol table |
| `ResolveCalls` | [Calls](#calls), external programs and external procedures |
| `ResolveDatabase` | [Tables, columns and native files](#tables-and-columns) |

The package works entirely with the [intermediate representation](data-model.md#intermediate-representation) and leaves its inputs unchanged.

## Contract of ResolveIncludes

```go
func ResolveIncludes(sources []Source) (*Result, error)
```

**Input.** One `Source` for each recognized file, in any order:

| Field | Content |
|---|---|
| `File` | The `SourceFile`. Its role is ignored |
| `Unit` | The `ParsedUnit`; `nil` exactly if the file is `FAILED` or `SKIPPED` |
| `Diagnostics` | Problems found before the file was parsed, such as `UNSUPPORTED_LANGUAGE` |

**Output:**

| Field | Content |
|---|---|
| `Files` | All files, sorted by path, with their final role. The status takes only the diagnostics of the parser into account; `Resolve` [completes it](#final-status) |
| `Files[i].Unit` | The `ParsedUnit` if its declarations and references count, otherwise `nil`. The next steps only look at files with a unit |
| `Files[i].Included` | The files that this one includes directly, in the order of the directives and without repetitions. Files of the same directive are sorted by path. Directives in procedures count as well, so this list does not say [which names are visible](#visible-names) |
| `Readings` | What the text of each file means at each [place](#places-of-files) where it is included. In the order of the files, at least one for each |
| `Includes` | One link for each directive and each file it matches, with resolution, scope, number of the enclosing procedure and location. `UnknownOwner` says that this procedure has no readable name. `Reading` and `Included` are the readings that the link connects, and `Structure` is the number of the data structure around the directive |
| `Diagnostics` | All diagnostics that count, in the order of the files. They are not numbered yet |

Files refer to one another by their position in `Files`, and readings by their position in `Readings`.

The links receive a source entity after programs and procedures have been created, during `BuildEntities`. See [owners of includes](#owners-of-includes).

An error is returned only if the input contradicts itself: a path is given twice, a unit or a diagnostic belongs to another file, the identifier does not fit the path, the status does not fit the unit, or a diagnostic contradicts the [catalog of codes](data-model.md#diagnostic-codes) or has no message. This is a mistake of the caller, never a problem of the analyzed project.

## Steps

```mermaid
flowchart TD
    A[Sort files by path and build the index] --> B[Start with files that count in any case]
    B --> C{File left?}
    C -->|yes| D[Find the files for its directives]
    D --> E[They become copybooks and count, too]
    E --> C
    C -->|no| F[Find groups of files that include each other]
    F --> P[Find the places of all files]
    P --> G[Set roles and status, collect diagnostics]
    D -.->|no match| U[UNRESOLVED_INCLUDE]
    D -.->|several matches| M[AMBIGUOUS_REFERENCE]
    F -.-> Y[CIRCULAR_INCLUDE]
    P -.->|text cannot stand there| W[SYNTAX_ERROR]
    G -.->|format only for copybooks, not included| X[UNSUPPORTED_FORMAT]
```

## Finding included files

The parser has already turned each directive into [file patterns](analysis-pipeline.md#5-build-intermediate-representation). The resolver takes the first pattern that matches at least one file and ignores the others.

| Pattern | Matches |
|---|---|
| `copybooks/customer.rpgleinc` | Exactly this path |
| `src/CUSTOMER.*` | Files with this name in `src` |
| `**/QRPGLESRC/PRICE.*` | Files with this name in any directory `QRPGLESRC`, also in one directly below the project root |
| `**/LIB/QRPGLESRC/PRICE.*` | The same, but only if the directory is in `LIB` |

- Case is ignored in all parts, also for letters outside of ASCII. Two paths that differ only in case both match.
- Only `**/` at the start and `.*` at the end are special. All other characters, such as `[`, `?` and `*`, stand for themselves.
- `NAME.*` matches every file whose name starts with `NAME` and a dot. `ORDER.*` therefore finds `ORDER.pgm.rpgle`, because the name of a program [ends at the first dot](data-model.md#program).
- `.*` matches only files in the language of the including file. A complete path can lead to any recognized file.
- `FAILED` and `SKIPPED` files are found like all others.

| Matches | Links | Diagnostic |
|---|---|---|
| None, or no patterns | None | `UNRESOLVED_INCLUDE` |
| One | One, `EXACT` | None |
| Several | One for each file, `AMBIGUOUS` | One `AMBIGUOUS_REFERENCE` for the directive |

**Index.** Files are stored in a sorted list under keys with the name first and the directories from the inside out, such as `RPGLE/PRICE/QRPGLESRC/LIB/`. All matches of a pattern stand next to each other, so a search does not look at other files, not even at those with the same name in another library.

## Roles and status

One file format is supported only for copybooks, and the parser cannot know whether another file includes the current one. Such files have `copybookOnly` in their unit. The resolver finds out by following directives:

1. Parsed files without `copybookOnly` and all `.rpgleinc` files count in any case.
2. Every file that is included by a file that counts is a copybook and counts as well. If it was parsed, its own directives are followed.
3. A `copybookOnly` file that was not reached is a program in an unsupported format. Its declarations, references and diagnostics are dropped, and its directives have no effect on other files.

| File | Role | Status |
|---|---|---|
| `.rpgleinc`, or included by a file that counts | `COPYBOOK` | See below |
| Other parsed file that counts | `PROGRAM_SOURCE` | See below |
| `copybookOnly` file that was not reached | `null` | `SKIPPED`, with a single `UNSUPPORTED_FORMAT` |
| Other `FAILED` or `SKIPPED` file | `null` | Unchanged |

A parsed file that counts is `PARTIAL` if the parser reported one of the codes [listed in the data model](data-model.md#sourcefile), otherwise `PARSED`. The status in the input is not used for this. Unresolved, ambiguous and circular includes do not change the status. Files that were not parsed keep their status, even as copybooks.

## Circular includes

The resolver retains all links in a cycle and visits each file once.

Files that include each other, directly or through others, form a group (a strongly connected component, found with Tarjan's algorithm). Each group gets one `CIRCULAR_INCLUDE`: in its first file by path, at the first directive of this file that leads to a file of the group or to itself. Two cycles with a common file are one group. A file that includes itself is a group of its own, unless it also belongs to a larger one. Then the larger group gets the only diagnostic.

Only files that count are looked at.

## Places of files

A copybook can [contain only a part of a declaration](rpgle-parser.md#files-inside-declarations), so the meaning of its text depends on where it is included. The resolver knows all directives. It takes the [place](data-model.md#intermediate-representation) of each one and chooses the result of the parser that belongs to it:

| Place of the text | Meaning | Names outside of procedures |
|---|---|---|
| `CODE` | The unit itself | Visible as described under [visible names](#visible-names) |
| `STRUCTURE` | Subfields | The same |
| `QUALIFIED` | Subfields | Not visible: `amount` alone is another name |
| `INTERFACE` | Parameters | Visible as described under [visible names](#visible-names) |
| `PROTOTYPE` | Parameters | Not declared at all |
| `ENUMERATION` | Constants, which are [not supported](mvp-scope.md#supported-constructs) | Not declared; the `dcl-enum` has a diagnostic |

- The search starts with the files that no other file includes. Their place is `CODE`.
- A directive outside of all declarations passes the place of its own file on. A copybook with subfields can therefore include another one. Directives in a declaration or procedure lead to the place that they stand in.
- A file has one reading for each of its places. If one program includes it in a data structure and another one outside, both meanings count: each program sees the names of its own reading, and the diagnostics of both appear, each only once.
- Each file is visited once for each of the six places, and again only if it stands in [another number of data structures](#nesting-across-files). There are at most 31 such numbers, so cycles end, and a shared tree is not copied for every program. If the files of a cycle are included by no other file, all of them start with the place `CODE`.
- If one of the statements [cannot stand](rpgle-parser.md#files-inside-declarations) at a place, the directive gets `SYNTAX_ERROR`. The included file is not blamed, because it can be right elsewhere. At the place `STRUCTURE` this is also true for a `dcl-ds`: only a structure that is qualified or nested itself [can contain another one](rpgle-parser.md#scopes). What the file declares is kept.

The entities of a copybook are created once and always belong to the copybook, never to one of the programs. The subfield `amount` in the example is `variable:@copybooks/audit.rpgleinc:AMOUNT`, however many structures contain it. The structure in the program is not its owner, because the declaration stands in another file, and there can be several.

### Nesting across files

Up to [30 data structures](rpgle-parser.md#scopes) can be nested in each other, and it does not matter in which files they stand. The parser counts the structures of one file. The resolver adds those around the directives:

```rpgle
// APP.rpgle                      // address.rpgleinc
dcl-ds customer qualified;        dcl-ds address;          // depth 2
  /copy address.rpgleinc            /copy city.rpgleinc    // the next one has depth 3
end-ds;                           end-ds;
```

- Each file has a set of the numbers of structures around its text, from 1 to 30. The number 31 means that the text stands in a structure that is skipped. A set of 32 bits is enough, however many paths lead to the file. Only the place `QUALIFIED` has such a set, because no other declaration can contain a data structure. In a procedure, counting begins again.
- The first structure beyond the limit gets one `UNSUPPORTED_SYNTAX`, as in a single file. The diagnostic stands in the file with the structure.
- `Reading.Depth` is the smallest number of the set. What is too deep even there is skipped with everything inside it: it creates no variables and no references to tables, and its content that is not supported gets no diagnostic of its own, unless something in the same line is not skipped.
- If a file is included before the limit in one place and behind it in another, both count: the declarations and dependencies are kept, and the structure has the diagnostic. A dependency of a copybook exists only once, so impact analysis reports the programs of both places.
- A cycle that goes through a data structure gets deeper in every round until it reaches the limit. It then has `CIRCULAR_INCLUDE` and `UNSUPPORTED_SYNTAX`.

## Determinism and performance

- The input is sorted by path, by code point. After that, only the order of directives matters. The order of the input has no influence on the result.
- Following the directives and finding cycles takes time in proportion to the number of files and links. The number of links can be much larger than the number of directives if many directives fit many files.
- Building the index means sorting its keys, so the time grows slightly faster than their number: O(k log k). A file has one key for its path and one for each dot in its name. Each new pattern needs a binary search in the keys; the result is kept for the same pattern in other files.
- Finding the [places](#places-of-files) takes time in proportion to the links. A file is visited at most 31 times for the place `QUALIFIED` and once for each of the other five.
- Only direct includes are stored. A list of everything that a file includes through others would need far too much memory for long chains.
- No step uses recursion, so chains and cycles can have any length.

This is checked by [`TestPerformanceIncludes` and `TestPerformanceFragments`](testing.md#performance), `BenchmarkResolver` and `BenchmarkFragments`.

## Entities

```go
func BuildEntities(files *Result) (*Entities, error)
```

`BuildEntities` takes the result of `ResolveIncludes` and does not change it.

| Field | Content |
|---|---|
| `Programs` | One for each file with the role `PROGRAM_SOURCE`, in the order of the files |
| `Procedures`, `Variables` | One for each declaration that is used, in the order of the files and of the source |
| `Includes` | The `INCLUDES` dependencies, not numbered yet. Two directives in one line that include the same file are one dependency |
| `Diagnostics` | One `DUPLICATE_DECLARATION` for each declaration that is not used, and one `SYNTAX_ERROR` for each [constant that is none](#constants-that-can-be-calls), not numbered yet. Diagnostics of `ResolveIncludes` are not repeated |

```mermaid
flowchart LR
    F[Files with roles] --> P[Programs and copybooks]
    P --> D{Name free in its scope?}
    D -->|yes| E[Procedure, variable or prototype]
    D -->|no| X[DUPLICATE_DECLARATION]
    E --> S[Symbol table]
    E --> I[Owners of includes]
```

An error is returned only if the result of a parser contradicts itself, for example if the owner of a declaration does not exist, or if a declaration or reference has no place in its file: this place becomes the evidence. This is a mistake in the program, never a problem of the analyzed project.

External programs and procedures do not exist at this point. They are created when [calls](#calls) are resolved.

### Programs

The name of a program is the file name up to the first dot, in upper case. If several programs have the same name, the identifiers of all of them [contain the path](data-model.md#identifiers). Copybooks and files that are `FAILED` or `SKIPPED` do not count for this. Programs with the same name are not a problem by themselves, so there is no diagnostic.

### Procedures and variables

The owner is the innermost declaration around the name that adds a name to the [scope](rpgle-parser.md#scopes), otherwise the program or copybook:

| Declaration | Owner |
|---|---|
| Procedure | Program or copybook |
| Variable, constant, data structure or parameter | Procedure, program or copybook |
| Subfield or nested data structure | Data structure |
| Subfield of a structure without a name | What contains the structure |
| Subfield or parameter in a [copybook without the structure or interface](#places-of-files) | Copybook |

Prototypes are symbols, but no entities. Their parameters are not declared at all.

`externalName` is set for exported procedures. If the name is in a constant or variable, as in `extproc(theName)`, it stays `null` here, and the procedure is kept in a separate list until `ResolveCalls` [looks up the value](#external-names).

### Symbol table

```text
Project
├── ORDER.sqlrpgle            program:ORDER
│   ├── CUSTOMERID            variable
│   ├── CUSTOMERNAME          variable
│   └── NOTIFYCUSTOMER        procedure
│       └── NAME              variable
└── copybooks/invoice.rpgleinc
    └── PRINTINVOICE          prototype
```

Each file, procedure and data structure has a scope: its owner, the scope around it and a map of the names that are declared directly in it. The subfields of a structure that is not [qualified](rpgle-parser.md#declarations) can also be used without its name, so the scope around the structure has a second map that leads to them. Their owners and identifiers stay the same. If the scope itself declares the name, that comes first. A name stands for a procedure or variable, for a prototype, or for a procedure and its prototype. The values of constants are found through their declarations.

| Question | Answer |
|---|---|
| Which scope contains a reference? | By file and number of the enclosing procedure |
| What does a name mean in a scope? | A map lookup; the scopes around it and included files are not searched |
| Which files are included there? | A list for each file and each procedure |
| Which programs have a name? | Index by name |
| Which procedures are exported with an external name? | Index by external name with its case. All candidates are kept, those in copybooks as well |

Each copybook's declarations are recorded once, regardless of how many files include it.

### Duplicate declarations

A name can be declared once in a scope. Later declarations are reported and not used, whatever their kind.

| Same name in the same scope | Result |
|---|---|
| Two variables, constants, parameters or subfields, or two of different kinds | Duplicate |
| Two procedures | Duplicate |
| Two prototypes | Duplicate |
| Variable and procedure, or variable and prototype | Duplicate |
| Procedure and prototype | Allowed: the prototype describes the procedure |
| Procedure and prototype with `extpgm` | Duplicate: the prototype describes a program |
| Two native files (`dcl-f`), also of different devices or with different `extfile` or `extdesc` | Duplicate, but not in [branches that exclude each other](#files-in-conditional-branches) |
| Native file and anything else | Allowed, see below |

Different scopes can reuse names, including local and global names or names in separate structures and files.

Nothing inside a duplicate is used, and it gets no diagnostics of its own. If a procedure is declared twice, the variables of the second one do not become those of the first one, and its references have no scope. The same applies to a data structure: a duplicate with `extname` creates no dependency on its table. The number of the enclosing declaration in the [intermediate representation](data-model.md#intermediate-representation) tells both apart. The diagnostic says that dependencies may be missing.

**Native files have names of their own.** IBM documents one general rule: a symbolic name [must be unique within the procedure in which it is defined](https://www.ibm.com/docs/en/ssw_ibm_i_72/rzasd/symbol9.htm). The pages do not say whether a file can share its name with a variable, a procedure or a prototype, and no compiler was asked. LegacyScope therefore reports only what is certain: two files with one name. A wrong conflict would drop a real dependency.

- The first readable `dcl-f` of a scope is used, whatever its device. After a `dcl-f` for `WORKSTN`, one for `DISK` with the same name is a duplicate and has no table. The same applies after a file that is [not supported](rpgle-parser.md#tables), for example with `template`.
- A `dcl-f` that cannot be read takes no name.
- The tables of a duplicate are left out before any name is looked up. They are no targets, do not make [names without a schema](#tables-with-the-same-name) ambiguous, and an unknown or variable name in `extfile` gets no diagnostic. The diagnostics of the parser stay, such as `UNSUPPORTED_NATIVE_IO`, because they describe the text.

The status of the file does not change.

#### Files in conditional branches

Conditions are [not evaluated](rpgle-parser.md#conditional-branches), but `/if` and `/else` often choose between two versions of one file. A `dcl-f` is therefore only a duplicate if an earlier one with its name exists whenever it exists itself. That is true in two cases:

- One earlier `dcl-f` stands in the same branch, in a branch around the later one, or outside of all branches.
- All branches of an earlier block with an `/else` declare the file, and this block stands in the same branch as the later `dcl-f`, or in one around it. One of the branches always counts.

The second rule also applies to blocks inside of others: if all branches of the inner block declare the file, the branch around it does, too. A block without `/else` has one more alternative, in which nothing is declared.

| Earlier `dcl-f X` | Later `dcl-f X` | Result |
|---|---|---|
| In the branch of `/if` | In the branch of `/elseif` or `/else` | Both are used |
| In a branch | Later in the same branch, or in a block inside it | Duplicate |
| In a block inside a branch | Later in the branch around it | Both are used |
| Outside of all branches | In any branch | Duplicate |
| In a branch | After `/endif` | Both are used, because the condition can be false |
| In every branch of a block with `/else` | After `/endif` | Duplicate |
| In every branch of a block without `/else`, or in all but one | After `/endif` | Both are used |
| In a branch | In a branch of another block | Both are used, because the conditions are not compared |

- The message names the line of the earlier declaration. If only all branches together make it a duplicate, no single line always counts, so the message says that every branch of the block declares the file.
- The devices do not matter, only the name. A damaged `dcl-f` declares nothing, so its branch counts as one without the file.
- If the directives do not fit together, two files are only compared if no conditional directive stands between them: an additional table is better than a missing one.
- `CONDITIONAL_COMPILATION` says that branches were not chosen. For all files with a table, `UNSUPPORTED_NATIVE_IO` also sets `complete` to `false`.
- This rule is only for `dcl-f`. [All other declarations](#limitations) are compared without the branches.

### Constants that can be calls

`helper (1);` in the line after `dcl-c` can be a constant with the value `(1)`, or a call after a damaged `dcl-c`. The parser marks such a constant [with `mayBeCall`](rpgle-parser.md#constants-with-a-value-in-parentheses), because only the resolver knows which names are visible.

The same copybook can be included where a procedure or prototype has the name of the constant, and where none has it. The answer therefore depends on the place from which a name is looked up:

1. The [nearest declaration](#visible-names) is searched as for every other name.
2. If it is such a constant, the name is searched again without all of them.
3. If the second search finds a procedure or prototype, this one counts. Otherwise the constant counts.

This applies to calls, to the names in `extpgm`, `extproc`, `extfile`, `extdesc` and `extname`, and to the names of exported procedures. A program or procedure that includes a copybook never changes what a name means in another one.

The constant is left out for the whole project only if the second search finds a procedure or prototype where the constant itself stands. Otherwise it stays in the report, once for its copybook, whoever includes the file.

| Text | Result |
|---|---|
| `dcl-pr helper extpgm('REAL') end-pr;`<br>`dcl-c`<br>`helper (1);`<br>`helper(3:4);` | No constant and a `SYNTAX_ERROR` for lines 2–3; line 4 calls `REAL` |
| A program includes one copybook with the constant and another one with the prototype | The call in the program leads to `REAL`. The constant stays, with a `SYNTAX_ERROR` |
| Another program includes only the copybook with the constant | The name is a constant there |
| The procedure `HELPER` is only visible in another program | Constant `HELPER` |
| An array `HELPER` is nearer than the prototype | The array counts, as without the constant. If both stand in one scope, the second one is a [duplicate](#duplicate-declarations) |
| `dcl-c helper (1);` in one line | Constant `HELPER`. It hides a prototype of a copybook like any other constant |

The statement gets one `SYNTAX_ERROR` if a procedure or prototype has the name where the constant stands, or in any file or procedure that includes it, directly or through other files. The message says which of the two it is. The statement creates no call, because it can still be a constant.

Files that include each other start their searches at different points of the circle. If they lead to a variable and to a procedure with the name, the constant stays and gets the diagnostic, even if no search needs it.

A constant has no arguments. A call that finds only one with `mayBeCall` gets `UNKNOWN_SYMBOL`, so it is not lost silently.

### Owners of includes

| Directive | Source of `INCLUDES` |
|---|---|
| In a program | Program |
| In a copybook | Source file |
| In a procedure | Procedure |
| In a procedure that is a duplicate or has no readable name | Program or source file |

The place of the directive also decides [where the names are visible](#visible-names).

### Performance

Time and memory grow in proportion to the number of declarations and references. Finding a name does not depend on how many there are. All fields of the intermediate representation are checked, but a list of candidate tables that many columns share is read only once. This is checked by [`TestPerformanceEntities`](testing.md#performance), `BenchmarkEntities` and `BenchmarkLookup`.

[Constants that can be calls](#constants-that-can-be-calls) are not searched from every file, because each copybook of a long chain would then go through the rest of it again. The resolver goes through the files once, from the included to the including ones, for all names together. `TestPerformanceConstantChains` checks this with chains of 8,000 copybooks, also with another name and prototype in each of them.

Each file gets a [shared table](#shared-tables) of what the names mean there. It starts with that of the included files, and only the declarations of the file itself are added. An entry also contains the constants that still wait for a verdict. As soon as a file can call the name, all of them get theirs and leave the table. Names that stand for the same in all places share one entry, so hundreds of constants that one prototype file decides cost as much as one.

#### Shared tables

Thousands of copybooks can include one with thousands of names and each add only a few of their own. Copies of the table would need time and memory for each pair of a copybook and a name. `sharedTable` is therefore a binary tree that never changes. With *n* names:

- Finding or adding a name takes O(log *n*) steps. A new table has O(log *n*) nodes of its own and shares all others with the table that it was made from.
- Joining two tables creates one node for each part that is different in both. It skips every part that both share, and every part that only one of them has. The result for two parts is remembered, so other files with the same parts do not join them again. The preparation of a [search](#limit-of-the-preparation) can interrupt this after each node. If one table adds nothing, the result is the other one and not a copy.
- All tables belong to one analysis. Nothing is global, and nothing is left after the analysis.

If all files add names to the same shared part, the whole work is O(*m* log *n*) for *m* declarations and directives. This does not hold for every imaginable project. If thousands of copybooks include random selections of each other, nearly every file sees another set of names, and there is little to share. Such projects take more time than their size suggests, see [the measurements](release-readiness.md#limits-after-the-correction).

## Calls

```go
func ResolveCalls(files *Result, entities *Entities, config Config) *Calls
```

`ResolveCalls` takes the results of `ResolveIncludes` and `BuildEntities` and does not change them. `Config` contains the names of the programs that [run a command](analysis-pipeline.md#dynamic-calls); `DefaultConfig` has `QCMDEXC`.

| Field | Content |
|---|---|
| `Programs`, `Procedures` | External programs and procedures: they are called, but no analyzed file defines them. Each occurs once |
| `Exports` | External names of exported procedures that are given by a constant |
| `Dependencies` | The `CALLS` dependencies, not numbered yet |
| `Diagnostics` | Problems with calls and with the names of exported procedures, not numbered yet |

```mermaid
flowchart TD
    A[Possible call: name] --> B{What is the name?}
    B -->|variable, constant, parameter, subfield| C[Array element: dropped]
    B -->|procedure| D[CALLS to the procedure]
    B -->|no visible declaration| U[UNKNOWN_SYMBOL]
    B -->|prototype| E{External name known?}
    E -->|only at run time| Y[DYNAMIC_CALL]
    E -->|symbol not declared| U
    E -->|constant that is no name| S[UNSUPPORTED_SYNTAX]
    E -->|yes, program| P[Programs with this name]
    E -->|yes, procedure| Q[Procedures with this name]
    P --> N{How many?}
    Q --> N
    N -->|one| O[CALLS, EXACT]
    N -->|several| M[CALLS to each, AMBIGUOUS, and AMBIGUOUS_REFERENCE]
    N -->|none| X[CALLS to an external entity, and UNKNOWN_PROGRAM or UNKNOWN_PROCEDURE]
```

The target of a call always comes from a declaration. A name that is not declared is never compared with the names of files.

A statement with the [form of a declaration](rpgle-parser.md#files-inside-declarations), such as `total packed(11:2);`, proves no call. If such a statement stands outside of all declarations and `PACKED` happens to be a procedure, there is no dependency, but a `SYNTAX_ERROR`. If the name is not declared, it gets `UNKNOWN_SYMBOL` like any other.

### Visible names

The place of a directive decides where the names of a copybook can be used:

| Directive | The names are visible |
|---|---|
| Outside of procedures | In the whole file, and wherever this file is included |
| In a procedure | Only in this procedure |
| In a procedure that is a [duplicate](#duplicate-declarations) | Nowhere |
| In a procedure whose name cannot be read | Nowhere |
| In a data structure that is a duplicate | Nowhere |
| In a data structure that is qualified, or whose name cannot be read | Subfields nowhere, all other names as if the structure were not there |
| In a prototype | Parameters nowhere |

Name lookup uses the first declaration found in this search order.

1. Declarations of the enclosing procedure
2. Copybooks that this procedure includes
3. Declarations of the file
4. Copybooks that the file includes outside of procedures

Outside of procedures, the search starts with step 3. Each copybook is followed by what it includes itself outside of its procedures.

```text
APP.rpgle
├── /copy global.rpgleinc
│   └── /copy common.rpgleinc
├── procedure FOO
│   └── /copy alpha.rpgleinc
│       └── /copy private.rpgleinc
└── procedure BAR
    └── /copy beta.rpgleinc

In APP:  APP, global, common
In FOO:  FOO, alpha, private, APP, global, common
In BAR:  BAR, beta, APP, global, common
```

If `global`, `alpha` and `beta` all declare `doWork`, `FOO` calls that of `alpha`, `BAR` that of `beta`, and all other code that of `global`. If only `alpha` declares it, `BAR` and the code outside of procedures get `UNKNOWN_SYMBOL`.

- The rule is the same for all names: procedures, prototypes, variables, parameters, constants, and subfields that can be used without the name of their structure. An array in `alpha` hides a prototype of the file in `FOO`, so `doWork(1)` is no call there.
- The order of the statements does not matter: a directive also counts for a call in front of it.
- If the names are visible nowhere, the directive still creates `INCLUDES` and counts for roles and cycles. A damaged `dcl-proc` therefore never adds names to the rest of the file.
- Steps 2 and 4 look at each file once, so cycles do not matter.
- A copybook does not see the names of the program that includes it. The only exception is described under [external names](#external-names).
- If a scope has a procedure and its prototype, the procedure decides.
- References in a procedure that is a [duplicate](#duplicate-declarations) are skipped.

### External names

The external name of a prototype is a literal or a symbol:

| Symbol | Result |
|---|---|
| Constant with a text | The text is used like a literal. For programs, everything up to the last `/` and blanks around the name are ignored. The name of a procedure is the whole text |
| Constant with an empty text or only blanks, or for a program with nothing after the `/`, as in `'LIB/'` | `UNSUPPORTED_SYNTAX`: the text is known, but it is no name |
| Constant that is not a character literal | `DYNAMIC_CALL` |
| Variable, parameter, subfield (also as `names.report`) or anything else | `DYNAMIC_CALL`. Initial values and assignments are not evaluated |
| Not declared | `UNKNOWN_SYMBOL` |

The symbol is looked up like [any other name](#visible-names), but in two places:

1. **Where the prototype is declared.** For a prototype in a copybook, this is the copybook with the files it includes.
2. **Where this copybook is included.** If the prototype was found through a directive in the calling procedure, the search starts in this procedure, otherwise in the calling file.

The second place exists because a prototype in a copybook can use a constant of the program. Two procedures can therefore call different programs through the same prototype:

```rpgle
dcl-proc foo;
  dcl-c TARGET 'ALPHA';
  /copy api.rpgleinc     // dcl-pr doWork extpgm(TARGET) end-pr;
  doWork();              // ALPHA
end-proc;

dcl-proc bar;
  dcl-c TARGET 'BETA';
  /copy api.rpgleinc
  doWork();              // BETA
end-proc;
```

If the copybook is included outside of the calling procedure, the constants of this procedure have no influence. If both scopes include the copybook, the procedure's scope takes precedence.

A constant that only another procedure declares or includes is never used.

The parser and the resolver read names with the same functions, `model.ObjectName` and `model.ProcedureName`. A literal that is no name is reported where the prototype is declared, and the prototype is left out, so its calls get `UNKNOWN_SYMBOL`. For a constant, the prototype is known, and each call gets the diagnostic. In both cases there is no `CALLS` and no external entity.

Exported procedures with a symbolic name are resolved before any call, and only where they are declared: the search starts in the procedure itself. If the name cannot be found out, `externalName` stays `null` and the diagnostic is at the declaration of the procedure. It can still be called by its own name in its file.

### Programs

Names are compared in upper case. If several programs have the name, all of them are targets.

If a file that was not analyzed has the name of an unknown program, the message contains its path. This applies to `FAILED` and `SKIPPED` files that no other file includes.

### Procedures

The procedure for a prototype with the external name `E` is searched in this order:

1. In the copybooks of the calling procedure, in the calling file, and in the copybooks of this file, in the [order for names](#visible-names). A procedure fits if it is exported as `E`, or if it is not exported and its own name is `E`. The search ends at the first file with a procedure that fits.
2. In all files, but only exported procedures.

Name comparisons are case-sensitive. A procedure without `extproc` has an uppercase name.

### Repeated calls

- Two calls of the same target from the same source with the same location are one dependency. If one of them is exact and the other one ambiguous, the dependency is `EXACT`.
- A problem is reported for each location of a call, and once if one statement has it several times.

### Performance of calls

- Nothing is searched for a name that no included file declares.
- The search for the nearest included file with a name can go [two ways](#two-ways-of-a-search) and takes the shorter one.
- The outcome of a prototype is kept for the file or the procedure in which it was found. It is never used for a procedure that sees other files.
- The nearest procedure with an external name is found in the same way. Nothing is searched or prepared for procedures unless a call or an export needs one from an included file.
- No step uses recursion that depends on the number of files. The depth of a shared table is the number of bits of the number of names.

This is checked by [`TestPerformanceCalls` and `TestPerformanceWorkloads`](testing.md#performance), `BenchmarkCalls`, `BenchmarkWorkloads` and `BenchmarkPairs`.

#### Two ways of a search

- **A walk** goes through the included files in their order until one of them has the name. This is best for a few names. If thousands of procedures lead to the same tree of thousands of files, each of them walks through it again.
- **Prepared answers** say for all names of a file which included file is the nearest one. A file takes over the answers of the files that it includes. They are in [shared tables](#shared-tables), so files and procedures that include the same tree share them, also the answer that there is no such file. This is best for many searches in the same files. If a procedure joins two copybooks with hundreds of names each and calls only one of them, nearly all of this work is wasted.

The better way depends on the whole project and is not known in advance. The resolver therefore takes both in turns and ends with the first answer. Everything that was prepared is kept for the next search.

##### Counted steps

Both ways count their work in steps:

| Work | Steps |
|---|---|
| Going to an included file | 1 |
| Reading the directives of a file or procedure | 1 for each directive |
| A new search in files that the walk has already reached | 1 for each file that is compared |
| Starting a walk for another file or procedure | 1 for each file of the walk before |
| Any action of the preparation | 1 |
| Each new node of a shared table | 8 in addition |

Reading all files and declarations for the preparation is counted as eight steps for each file, each directive outside of procedures and each entry in the lists of files that declare a searched name. The preparation begins only when the walks have taken this number of steps.

##### Limit of the preparation

An action of the preparation starts only if the preparation has taken fewer steps than all walks so far. One action does one of these:

- It enters one name of a file into the table of the file. This is one new way through the table, with *b* + 1 nodes.
- It continues a merge of two tables until this needs one new node. This also applies to files that include each other.
- It goes on to the next included file or to the next file of a circle.

*b* is the depth of the tables. It depends on *L*, the number of lists: *b* = ⌈log₂ *L*⌉, and *b* = 0 for *L* ≤ 1. A list contains the included files that declare one searched name. A name has a second list if some of these files, but not all, declare it only as a [constant that is skipped](#constants-that-can-be-calls) in some places, so *L* can be larger than the number of names. For the search by external names, *L* is the number of these names.

So one action takes at most *B* = 1 + 8 (*b* + 1) steps, and the preparation is always less than *B* steps ahead of the walks:

| *L* | *b* | *B* |
|---:|---:|---:|
| 0 or 1 | 0 | 9 |
| 128 | 7 | 65 |
| 129 | 8 | 73 |
| 4,096 | 12 | 105 |
| 1,000,000 | 20 | 169 |

One way through a table cannot be interrupted, because the table would not be complete. The size of a file does not matter.

An interrupted preparation goes on where it stopped, also after searches in other procedures. If several procedures need the same merge, they work on the same nodes, so interruptions cause no additional node.

##### What this promises, and what not

The preparation never starts an action after it has done as much as the walks. So both together need at most about twice as many steps as the better one of them would alone, and the last action of each. The last action of a walk can be as large as the number of directives in one file. This is a promise about counted steps, not about time.

- **It is checked, not proved.** `TestShorterWay` compares both ways together with each of them alone. It accepts 9/4 of the steps of the better one, and 500 more, for all shapes of the performance tests with calls and 600 random projects. All three must find the same calls and diagnostics in the same order. `TestLimitOfPreparation` interrupts the preparation at random places and checks the limit after each part. `TestStartOfPreparation` checks for 13 values of *L* from 0 to 4,097 that nothing is prepared too early, and that entering a name takes exactly *B* steps.
- **Steps are not time.** A step of a walk, a lookup in a map and a new node take different times, and these depend on the computer, on the memory and on the garbage collector. We [measured](release-readiness.md#steps-and-time) that both ways together take 1.0 to 1.4 times as long as the walk in projects where the preparation is not needed.
- **Both ways can be slow.** If thousands of files include random selections of each other, neither is short, and we know no algorithm that takes linear time for every graph of includes. If the project has *k* × *k* procedures that each include two of *k* copybooks with *k* names, reading them already takes *k* × *k* steps, and the resolver grows like that.

##### Single searches

| Search | Costs |
|---|---|
| The first one in a file or procedure | The walk up to the declaration, or what is still missing in the prepared answers. With complete answers, O(log *n*) for *n* names |
| The same one again | One lookup in a map, or O(log *n*). A file and its procedures keep their walks apart |
| Another name in the same file or procedure | The walk goes on where it stopped |

Files that include each other can give different answers, because the order depends on the file where the search starts. If several of them declare a name, there is no common answer, and only the walk finds it.

`TestWorkOfLookups` checks that the steps for a common tree grow like the project.

## Tables and columns

```go
func ResolveDatabase(files *Result, entities *Entities) *Database
```

`ResolveDatabase` takes the results of `ResolveIncludes` and `BuildEntities` and does not change them. It does not depend on `ResolveCalls`.

| Field | Content |
|---|---|
| `Tables` | Every table that the code names, once for the project, sorted by identifier |
| `Columns` | Every column that the code names, for each table that can own it, once and sorted in the same way |
| `Dependencies` | `READS`, `WRITES`, `UPDATES`, `DELETES` and `REFERENCES`, not numbered yet |
| `Diagnostics` | Problems with names of files and tables, not numbered yet. Diagnostics of the parser, such as `UNSUPPORTED_NATIVE_IO`, are not repeated |

It works in two passes, because a name can depend on a table in a later file:

```mermaid
flowchart TD
    A[Reference that counts] --> B{Name given by}
    B -->|literal| T[Index of all tables]
    B -->|constant| K{Name of a file?}
    K -->|yes| T
    K -->|no| N[UNSUPPORTED_SYNTAX]
    B -->|variable| Y[DYNAMIC_FILE]
    B -->|not declared| U[UNKNOWN_SYMBOL]
    T -.->|all tables are known| C{Schema given, or no other table with this name?}
    C -->|yes| X[EXACT]
    C -->|no| M[AMBIGUOUS for each table, and AMBIGUOUS_REFERENCE]
```

References in procedures that are [duplicates](#duplicate-declarations), and those of duplicate structures and files, are left out before the first pass, so they do not make other names ambiguous.

### Tables with the same name

The code does not say in which schema a table without one is found at run time. If the project also uses tables with this name in a schema, all of them are candidates:

| Statements of the project | Dependencies |
|---|---|
| `DELETE FROM ORDERS` | `ORDERS`, `SALES.ORDERS` and `ARCHIVE.ORDERS`, each `AMBIGUOUS` |
| `DELETE FROM SALES.ORDERS` | `SALES.ORDERS`, `EXACT` |
| `DELETE FROM ARCHIVE.ORDERS` | `ARCHIVE.ORDERS`, `EXACT` |

Without the first statement, the other two are not ambiguous, and there is no table `ORDERS`. Names are compared as the parser stored them, so `"Orders"` is another table than `ORDERS`.

### Columns

The parser gives every column the [tables that can own it](sql-parser.md#tables-of-a-column). Each of them can again stand for several tables, if it has no schema. All of these tables are candidates, without repetitions:

| Tables of the query | Other tables in the project | `STATUS` |
|---|---|---|
| `CUSTOMERS` | | `CUSTOMERS.STATUS`, `EXACT` |
| `CUSTOMERS A JOIN CUSTOMERS B` | | `CUSTOMERS.STATUS`, `EXACT` |
| `CUSTOMERS C JOIN INVOICES I` | | `CUSTOMERS.STATUS` and `INVOICES.STATUS`, `AMBIGUOUS` |
| `CUSTOMERS` | `SALES.CUSTOMERS` | `CUSTOMERS.STATUS` and `SALES.CUSTOMERS.STATUS`, `AMBIGUOUS` |

- A column that another statement uses with one of the tables stays ambiguous. This would only show that this table has the column, and not that the others do not have it.
- An ambiguous column exists in `Columns` once for each candidate.
- `SELECT *` creates no columns. The dependency on the table has `allColumns` instead.
- The same column can be read, changed and referred to in one statement. These are different dependencies.
- Each ambiguous column of a statement gets one `AMBIGUOUS_REFERENCE`, however often it is used and however many candidates it has. The message names up to three of them. An ambiguous table gets one of its own.

### Names of files

A constant in `extfile`, `extdesc` or `extname` is read like a literal: `FILE`, `LIBRARY/FILE` or `*LIBL/FILE`. The parser and the resolver use the same function, `model.FileName`. The constant is looked up like [any other name](#visible-names) in the procedure or file with the declaration.

| Symbol | Result |
|---|---|
| Constant with the name of a file | The table |
| Constant with another text, such as `'LIB/FILE(MEMBER)'` or an empty one | `UNSUPPORTED_SYNTAX`, as for a literal |
| Constant that is not a character literal | `DYNAMIC_FILE` |
| Variable, parameter, subfield (also as `names.file`) or anything else | `DYNAMIC_FILE`. Initial values and assignments are not evaluated |
| Not declared | `UNKNOWN_SYMBOL` |

Other names in the same declaration are not affected.

### Repeated references

Within one source, two references of the same type to the same target with the same location are one dependency. It is `EXACT` if one of them is exact, and has `allColumns` if one of them has it. Each problem is reported once per location.

### Performance of tables and columns

Time and memory grow in proportion to the number of references and of dependencies. All tables with a name are found with one map lookup. A list of candidates that many columns share is read once. Lists with the same tables, as for the aliases in `FROM T A, T B`, count as one, and the same column with the same candidates is worked out once. The result itself can be large: 100 columns with 100 candidates each are 10,000 dependencies. This is checked by [`TestPerformanceDatabase` and `TestPerformanceWorkloads`](testing.md#performance), `BenchmarkDatabase` and `BenchmarkWorkloads`.

Many statements can stand in the same line, and each can name a common table and one of its own: `... from T, U1; ... from T, U2;` and so on. If `T` has no schema and stands for hundreds of tables, their columns are the same dependencies in every statement. The resolver therefore remembers which name of several tables it has already resolved for a source, a line, a type of use and a column, and only adds the tables that are new. The count and the first three tables for the message are found without the complete list. A use in another line has its own evidence and is always added.

## Resolved project

```go
func Resolve(sources []Source, config Config) (*ResolvedProject, error)
```

`ResolvedProject` contains all lists of the [report](data-model.md#analysisresult) except for the impact: files, programs, procedures, variables, tables, columns, dependencies and diagnostics. No list is `nil`, and nothing in it is shared with the sources.

```mermaid
flowchart TD
    A[Sources] --> B[ResolveIncludes]
    B --> C[BuildEntities]
    C --> D[ResolveCalls]
    C --> E[ResolveDatabase]
    B --> F[Merge]
    C --> F
    D --> F
    E --> F
    F --> G[Final status of files]
    G --> H[Sort and number]
    H --> I[ResolvedProject]
```

Inconsistent input returns an error without a result. The conditions are those of `ResolveIncludes` and `BuildEntities`.

### Merged lists

- Entities inside and outside of the project are in the same lists; `external` tells them apart.
- `externalName` of a procedure whose name is in a constant is filled in from `Calls.Exports`.
- The diagnostics of the scanner and the parsers are already in the result of `ResolveIncludes`, so they are not added again. Diagnostics that are equal in all fields are kept once.

### Final status

A parsed file is `PARTIAL` if any step reports one of the [codes that say so](data-model.md#sourcefile) for it. This can be known only after all steps: here, the text of the constant is no name of a file.

```rpgle
dcl-c NAME '';
dcl-ds row extname(NAME) end-ds;   // UNSUPPORTED_SYNTAX, so the file is PARTIAL
```

- The file is the one in `fileId` of the diagnostic. A problem in a copybook does not change the programs that include it. A call that fails because of a constant in a copybook is a problem of the calling file.
- `FAILED` and `SKIPPED` never change.
- `mayHideDependencies` has no influence. A file with only a `DYNAMIC_CALL` is `PARSED`.

### Order and numbers

`Resolve` puts all lists in the [order of the report](data-model.md#analysisresult) and numbers dependencies and diagnostics from 1. It does so, and not the report, because paths in the impact analysis refer to the numbers. The report keeps them. The order of the sources has no influence.

### Performance of Resolve

Merging is linear and sorting takes O(n log n). This is checked by [`TestPerformanceResolve`](testing.md#performance) and the benchmarks `BenchmarkResolve...`; `BenchmarkMerge` measures only what is added to the steps.

## Limitations

- Conditional directives are [not evaluated](analysis-pipeline.md#4-parse), so a cycle that a compiler never sees is reported, too.
- `**/` can match directories that are no libraries. The resolver does not know the library list of a job, so several matches stay ambiguous.
- For the same reason, a name that is declared in two branches of a condition is reported as a duplicate, and only the first branch is used. Such code is valid. `DUPLICATE_DECLARATION` points to it, and `complete` is `false`. If two branches both contain a whole procedure with the same name, everything in the second one is missing, also its files. A `dcl-f` alone has [a better rule](#files-in-conditional-branches).
- A conflict between a variable and a subfield that can be used without the name of its structure is not reported. The variable is used.
- A procedure whose name cannot be read has no scope. Its calls are not analyzed, and what it includes is visible nowhere. The `SYNTAX_ERROR` for its name says that dependencies may be missing.
- The subfields of a copybook that is included in a data structure belong to the copybook, not to the structure. If two copybooks, or a copybook and the program, declare the same subfield for one structure, this is not reported.
- A constant for the name of a file in a copybook is not searched in the programs that include it, unlike the [external name](#external-names) of a prototype. The dependency belongs to the copybook, and each program could have another value. The declaration gets `UNKNOWN_SYMBOL`.
- Two `dcl-f` with the same name are only recognized as duplicates in one file. If one of them is in a copybook, both create dependencies. The same applies to all other declarations.
- Values of variables are never followed, so a call is dynamic even if the program sets the name only once.
- A program that includes itself, or that another file includes, becomes a copybook and defines no program.
- Paths are compared character by character. `é` as one character and as `e` with an accent are different. Letters without a simple counterpart are different, too, such as `ß` and `SS`.
