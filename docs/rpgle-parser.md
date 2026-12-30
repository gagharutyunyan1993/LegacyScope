# RPGLE Parser

The package `internal/parser/rpgle` turns the tokens of the [lexer](lexer.md) into the [intermediate representation](data-model.md#intermediate-representation). It is built in steps:

| Step | State |
|---|---|
| [Statements](#statements): group tokens, set damaged statements apart | Done |
| [Declarations](#declarations) and [scopes](#scopes) | Done |
| [References](#references): calls, `/copy` and `/include`, `dcl-f`, `extname` and `ext` | Done |
| References: [SQL](#sql) | Done, by the [SQL parser](sql-parser.md) |


## Contract

```go
func Parse(file model.SourceFile, text string) model.ParsedUnit
```

- `Parse` reads one file. The text must be [normalized](analysis-pipeline.md#3-read-source). Any text is accepted.
- It opens no files, resolves no names and assigns no identifiers. The same input always gives the same result.
- `Declarations` have the order of the source. Declarations with the same name are all kept; the resolver reports duplicates.
- `References` have the [order](#order) of their names in the source, and repeated ones are all kept. The resolver finds out what they refer to.
- `Diagnostics` are sorted by their first line and not numbered.
- `CopybookOnly` is `true` for column-limited sources.

## Statements

The splitter groups tokens into statements without interpreting them.

```go
type statement struct {
	Kind     statementKind
	Tokens   []lexer.Token
	Location model.SourceLocation
}
```

| Kind | Content |
|---|---|
| `statementRPG` | Tokens of an RPGLE statement, including its semicolon. All parentheses are balanced |
| `statementSQL` | One `SQL_BLOCK` |
| `statementDirective` | One `DIRECTIVE`, also `**FREE` and the line that starts compile-time data |
| `statementFixed` | `FIXED_LINE` tokens on consecutive lines |
| `statementInvalid` | Tokens of a damaged statement. They are kept, but must not be interpreted |

- Every token except `EOF` belongs to exactly one statement. The lexeme of a name that is split with `...` is replaced with the [joined name](lexer.md#tokens), so the parser compares split words of the language like all others. Positions and the lexer result are not changed.
- Statements are sorted by their first token.
- `Location` has the physical lines of the first and last token. The exact range in the text is from the start of the first token to the end of the last one.
- `Tokens` is a part of one shared list, not a copy. The only exception is a statement with a directive inside. The list is the one of the lexer, or one copy of it if the source has split names.

Comments, blank lines and the end of the file create no statements. A semicolon on its own produces an empty statement.

## Splitting rules

An RPGLE statement ends at its semicolon. Semicolons in literals, comments and SQL are not separate tokens, so they need no special rule.

A directive is always a statement of its own, even if it lies inside another statement. That statement then comes first and contains all other tokens:

| Source | Statements |
|---|---|
| `x = a`<br>`/if defined(B)`<br>`+ b`<br>`/endif`<br>`;` | `x = a + b ;`<br>`/if defined(B)`<br>`/endif` |

Conditional directives are [not evaluated](analysis-pipeline.md#4-parse), so a statement contains the tokens of all its branches. The file gets one `CONDITIONAL_COMPILATION`, located at the first such directive.

### Conditional branches

The directives `/if`, `/elseif`, `/else` and `/endif` divide a file into branches. The parser does not know which of them a compiler would use, but it knows which ones exclude each other. It enters the branch of every `dcl-f`, and the resolver uses it to find [duplicates](symbol-resolver.md#files-in-conditional-branches). A declaration belongs to the branch in which it starts.

The branches of one block exclude each other, and a block can stand inside a branch of another one. If the block has an `/else`, one of its branches always counts; otherwise it is possible that none does. `/define`, `/undefine` and `/eof` start no branch.

The directives do not fit together if a block has no `/if` or no `/endif`, or if another branch follows its `/else`. Nobody knows then which of them is missing. Every part of the file between two of these four directives counts as a branch of its own, and nothing is known about two of them. This gets no diagnostic of its own; `CONDITIONAL_COMPILATION` points to the first directive.

### Fixed-format lines

Each block of consecutive fixed-format lines gets one `UNSUPPORTED_SYNTAX` diagnostic. Blank lines, comments, directives and free-form code break up these blocks.

## Names and literals

Tokens preserve their original spelling. The lexer supplies their values using shared continuation rules.

```go
func (r Result) Name(token Token) string
func (r Result) Literal(token Token) (prefix, text string)
```

| Source | Result |
|---|---|
| `get...`<br>`    Customer` | `getCustomer` |
| `'O''Brien'` | `O'Brien` |
| `'ABC+`<br>`   DEF'` | `ABCDEF` |
| `'ABC-`<br>`   DEF'` | `ABC   DEF` |
| `'ABC+`<br>`// comment`<br>`   DEF'` | `ABCDEF` |
| `x'F1F2'` | Prefix `X`, text `F1F2` |

- The case is kept in names and literals. Names are [normalized](data-model.md#conventions) by a later step.
- Between the parts, blank lines, comments and the ignored columns of column-limited sources are left out.
- In literals with the prefix `X`, `U` or `G`, leading blanks of the next line are left out after `-` too, as [documented](https://www.ibm.com/docs/en/i/7.5.0?topic=entries-continuation-rules).
- The content of literals with a prefix is not decoded.

## Declarations

| Source | Declaration |
|---|---|
| `dcl-s` | `VARIABLE` |
| `dcl-c` | `CONSTANT` |
| `dcl-ds` | `DATA_STRUCTURE`; none for `dcl-ds *n` |
| Subfield, with or without `dcl-subf` | `SUBFIELD` |
| Parameter in `dcl-pi`, with or without `dcl-parm` | `PARAMETER` |
| `dcl-proc` | `PROCEDURE` |
| `dcl-pr` | `PROTOTYPE` |

- **Names** are stored in upper case. Members with the name `*n` create no declaration.
- **Location** is the statement that declares the name. For `dcl-ds` and `dcl-pr` this is only the first statement, as for [evidence](data-model.md#dependency). Procedures reach from `dcl-proc` to `end-proc`.
- **Data types** are the [data-type keywords](https://www.ibm.com/docs/en/ssw_ibm_i_75/rzasd/datatypekw.htm) and `sqltype`, with their parameters as written in the source. A type on several lines is joined to one. `like`, `likeds` and `likerec` name another declaration and not a type, so `dataType` is `null`.
- **Predefined subfields** have a reserved word in place of the data type, as in `statusCode *status;`. They are `SUBFIELD` declarations with the `dataType` `null`; the types and lengths behind the words are not determined. The words, in any case, are those of the [program status](https://www.ibm.com/docs/en/i/7.5.0?topic=exceptionerrors-program-status-data-structure) (`*PROC`, `*STATUS`, `*ROUTINE`, `*PARMS`) and the [file information data structure](https://www.ibm.com/docs/en/i/7.5.0?topic=structure-file-feedback-information) (`*FILE`, `*STATUS`, `*OPCODE`, `*ROUTINE`, `*RECORD`, `*SIZE`, `*INP`, `*OUT`, `*MODE`). They are accepted only for subfields and only as the first word. Any other special value there is a `SYNTAX_ERROR`.
- **Qualified** is `true` for data structures with `qualified`, [`likeds`](https://www.ibm.com/docs/en/ssw_ibm_i_75/rzasd/dlikeds.htm) or [`likerec`](https://www.ibm.com/docs/en/ssw_ibm_i_75/rzasd/dlikerec.htm), because the last two imply it, and for [structures inside others](https://www.ibm.com/docs/en/i/7.5.0?topic=structures-qualifying-data-structure-names). The names of their subfields can only be used together with that of the structure.
- **Values** of constants are stored only for character literals, directly or in `const(...)`. The text is not changed: it is not known yet whether it will be used as a program name. An empty text is stored, too, because it is known, unlike the value of an expression. Expressions are not evaluated.

The parameters of `dcl-pi` are variables of the procedure or, outside of procedures, of the program. The parameters of `dcl-pr` only describe an interface, so they are checked but not declared.

### External names

| Source | Linkage | External name |
|---|---|---|
| `dcl-pr payment extpgm;` | `PROGRAM` | Literal `PAYMENT` |
| `dcl-pr p extpgm('BILLING/INVOICE');` | `PROGRAM` | Literal `INVOICE`, qualifier `BILLING` |
| `dcl-pr p extpgm('*LIBL/INVOICE');` | `PROGRAM` | Literal `INVOICE` |
| `dcl-pr p extpgm(reportProgram);` | `PROGRAM` | Symbol `REPORTPROGRAM` |
| `dcl-pr calcTax;` | `PROCEDURE` | Literal `CALCTAX` |
| `dcl-pr p extproc('sendMail');` | `PROCEDURE` | Literal `sendMail` |
| `dcl-pr p extproc(*cl : 'sendMail');`, also `*cwiden` and `*cnowiden` | `PROCEDURE` | Literal `sendMail` |
| `dcl-pr sendMail extproc(*dclcase);` | `PROCEDURE` | Literal `sendMail` |

Literals keep their case. Blanks around the parts of a program name are removed. An exported procedure gets its external name by the same rules, from `extproc` in its `dcl-pi`. Without `export`, a procedure has no linkage.

These forms get `UNSUPPORTED_SYNTAX`:

- other external names, such as Java methods, expressions and literals that are empty or blank; the prototype is left out, and an exported procedure is kept without linkage
- prototypes with `overload`
- enumerations (`dcl-enum`), including their constants

Data structures that are [nested too deep](#scopes) get it, too.

## Scopes

`Scope` contains the names of the enclosing declarations. Procedures and named data structures add their name; `dcl-pi` and `dcl-ds *n` do not.

| Declaration | Scope |
|---|---|
| Variable, prototype or procedure of the file; parameter of the program | `[]` |
| Parameter or variable of the procedure `CALC` | `[CALC]` |
| Subfield of `ITEM` in `CALC` | `[CALC, ITEM]` |
| Subfield of `dcl-ds *n` in `CALC` | `[CALC]` |

If a name is declared twice, scopes do not say which declaration is meant. `Owner` does: it is the number of the innermost enclosing declaration that adds a name to the scope. References have it, too.

```mermaid
stateDiagram-v2
    state "File: empty scope" as File
    state "Procedure: scope P" as Procedure
    state "Members of dcl-ds, dcl-pi or dcl-pr" as Members
    [*] --> File
    File --> Procedure: dcl-proc P
    Procedure --> File: end-proc
    Procedure --> Procedure: dcl-proc, end-proc is missing
    File --> Members: dcl-ds, dcl-pi, dcl-pr
    Procedure --> Members: dcl-ds, dcl-pi, dcl-pr
    Members --> Members: nested dcl-ds and its end-ds
    Members --> File: end keyword, or other code
    Members --> Procedure: end keyword, or other code
    File --> [*]: end of file
```

After its members, a declaration returns to the scope that contains it.

- A data structure needs `end-ds` unless it has `likeds` or `likerec`. Prototypes and interfaces always need their end keyword. It can also stand in the first statement: `dcl-pi *n end-pi;`.
- A data structure can only contain another one if it is `qualified` or nested itself, [as documented](https://www.ibm.com/docs/en/ssw_ibm_i_75/rzasd/freesubfield.htm).
- Up to 30 data structures can be nested in each other. The file and the procedure do not count. The first structure that is too deep gets one `UNSUPPORTED_SYNTAX` and is skipped with everything inside it, up to its `end-ds`. After that, the structure around it continues. No declaration gets a wrong owner. The limit counts the structures of [all files together](symbol-resolver.md#nesting-across-files). If the `end-ds` is missing, the [usual rules](#missing-end-keywords) apply.
- Members with the name of an operation code need `dcl-subf` or `dcl-parm`. This is how a statement such as `return;` shows that an end keyword is missing.

## References

A reference is a place in the code that may become a [dependency](data-model.md#dependency).

- **Scope** is the enclosing procedure, or empty. A data structure never owns a reference.
- **Location** is the whole statement, on all its lines.
- Damaged statements create no references. Neither does the code of a procedure whose name cannot be read, because the owner is not known. Only [includes](#includes) are kept.

The parser describes the contents of a single file. The [resolver](analysis-pipeline.md#6-resolve-references) handles name lookup, copybook declarations, constant values, `UNKNOWN_SYMBOL` and related diagnostics.

### Order

References have the order in which their names stand in the source, not the order of their locations. A location is evidence and covers the whole statement, so it can start before a directive that stands between two calls:

```rpgle
x = first()
/copy A
  + second();
```

| Order | Reference | Lines |
|---|---|---|
| 1 | `CALLS FIRST` | 1–3 |
| 2 | `INCLUDES A` | 2 |
| 3 | `CALLS SECOND` | 1–3 |

- A call stands at its name, an include at its directive, and `extname` at its first parameter. Without `extname`, the reference of an external data structure stands at the name of the structure.
- Both tables of a `dcl-f` stand at the name of the file. The one used at compile time comes first.

### Calls

Every name before an opening parenthesis in an executable statement is a candidate for a call. Candidates have the type `CALLS`, the target kind `CALLABLE` and the name in upper case.

| Source | Candidates |
|---|---|
| `callp(e) sendMail();` | `SENDMAIL` |
| `total = roundAmount(price(a) + tax(b));` | `ROUNDAMOUNT`, `PRICE`, `TAX` |
| `message = %trim(getName(id));` | `GETNAME` |
| `quantities(1) = 10;` | `QUANTITIES` |

The final line may be a call or an array access. Name resolution determines which it is, even if the array is declared in the same file.

These are not candidates:

- built-in functions, and everything in declarations, `ctl-opt`, literals, comments and SQL
- the operation code at the start of a statement: `chain (id) CUSTOMERS;`
- `and`, `or` and `not`; `in` after an operand; `to`, `downto` and `by` after an operand in a `for` statement
- subfields after a dot: `row.items(1)`

In other places such words are ordinary names: `callp open(a);` calls `OPEN`, and `x = date(y);` calls `DATE`.

### Indirect calls

Some constructs pass a procedure or a program on, so that something else can call it. They prove no call, so they create no reference. But a call can be missing in the result, so the statement gets `UNSUPPORTED_SYNTAX`:

| Construct | What it passes on |
|---|---|
| [`%paddr`](https://www.ibm.com/docs/en/i/7.5.0?topic=functions-paddr-get-procedure-address), also in `inz` and in constants | The address of a procedure |
| [`%handler`](https://www.ibm.com/docs/en/i/7.5.0?topic=functions-handler-handlingprocedure-communicationarea) of `xml-sax`, `xml-into` and `data-into` | A procedure that is called for the parts of the document |
| [`%parser`](https://www.ibm.com/docs/en/i/7.5.0?topic=functions-parser-parser-options) of `data-into` | A program or procedure that reads the document |
| [`%gen`](https://www.ibm.com/docs/en/i/7.6.0?topic=functions-gen-generator-options) of `data-gen` | A program or procedure that writes the document |
| [`handler`](https://www.ibm.com/docs/api/v1/content/ssw_ibm_i_75/rzasd/fkwhandler.htm) of a `dcl-f` for `WORKSTN` or `PRINTER` | A program or procedure that carries out the operations on the file |

- There is one such diagnostic for each statement, however many targets it has. Its location is the whole statement.
- Everything else in the statement is kept: `sortRows(%paddr(compare));` is still a candidate for a call of `SORTROWS`, and `dcl-s ptr pointer(*proc) inz(%paddr(compare));` still declares `PTR`.
- A `DISK` file with a `handler` only gets its usual `UNSUPPORTED_NATIVE_IO`, which already says that something can be missing.
- Damaged statements only get their `SYNTAX_ERROR`. What is inside a data structure that is [nested too deep](#scopes) gets no diagnostic of its own.
- Only the built-in functions and the keyword count, not the same words in names, literals, comments or SQL. `handler();` is an ordinary candidate for a call.

### Includes

`/copy` and `/include` create a reference of the type `INCLUDES` with the target kind `FILE`, in both source formats and also inside other declarations. The name is the argument as written, without quotes. `pathPatterns` says which files it can mean, in order of preference. For a directive in `src/orders/ORDER.rpgle`:

| Argument | `pathPatterns` |
|---|---|
| `LIB/SRCFILE,MEMBER` | `**/LIB/SRCFILE/MEMBER.*`<br>`**/SRCFILE/MEMBER.*` |
| `SRCFILE,MEMBER` or `*LIBL/SRCFILE,MEMBER` | `**/SRCFILE/MEMBER.*` |
| `MEMBER` | `**/QRPGLESRC/MEMBER.*` |
| `copybooks/customer.rpgleinc` | `copybooks/customer.rpgleinc`<br>`src/orders/copybooks/customer.rpgleinc` |
| `../customer` | `src/customer`<br>`src/customer.rpgle`<br>`src/customer.rpgleinc` |
| `/project/customer.rpgleinc` | `project/customer.rpgleinc` |

- The [forms of the argument](https://www.ibm.com/docs/en/ssw_ibm_i_75/rzasd/cdcopy.htm) are told apart by a comma, a slash or a dot. An argument in single or double quotes is always a path.
- The argument ends at a blank, and everything after it is a comment. A path with blanks needs quotes.
- Everything between the quotes belongs to the path, including `//`, the other kind of quote and blanks at both ends. Only a blank can follow the closing quote. A doubled quote does not stand for a quote.
- `**/` at the start and `.*` at the end are the only wildcards. All other characters stand for themselves.
- The case is kept. Paths use `/`, and `\` is read as `/`. The parts `.` and `..` are resolved without looking at the file system.
- Patterns that lead out of the project are left out. If none is left, the list is empty and the reference is kept: the resolver reports it like any other missing file.
- A directive without a usable name gets `SYNTAX_ERROR` and creates no reference. Examples are `/copy LIB/,MEMBER`, `/copy ' '`, `/copy 'a.rpgle'.old`, `/copy 'it''s.rpgle'` and a missing closing quote.

The source of an include follows the [common rule](data-model.md#dependency): it is the innermost entity that contains the directive.

| Directive | Source | `scope` |
|---|---|---|
| In a program, outside of procedures | Program | Empty |
| In a procedure, also inside its data structures | Procedure | The procedure |
| In a copybook, outside of procedures | Source file | Empty |
| In a procedure whose name cannot be read | Program or source file | Empty |

In the last case the reference has the mark `unknownOwner`. The resolver needs it, because the names of such a copybook [are not visible](symbol-resolver.md#visible-names) in the rest of the file.

Other references in a procedure whose name cannot be read are discarded to prevent assigning them to the wrong source.

`place` names the innermost declaration around the directive, other than a procedure: a data structure, an interface, a prototype or an enumeration. For a data structure with a name, `declaration` is its number. If the [end keyword is missing](#missing-end-keywords), only a directive in front of a member surely belongs to the declaration. Any later one gets the place around it.

### Files inside declarations

A copybook can contain only a part of a declaration:

```rpgle
// APP.rpgle                      // copybooks/audit.rpgleinc
dcl-ds order qualified;           changedBy char(10);
  /copy copybooks/audit.rpgleinc  changedAt timestamp;
end-ds;                           amount packed(11:2);
```

In a data structure, `amount packed(11:2);` declares a subfield. By itself, the same text looks like a statement that calls `PACKED`. Neither the name of the type nor the extension of the file can decide between them, because a procedure can be named `packed`. Only the place of the directive can, and the parser does not know it: it reads one file at a time.

The parser therefore reads such a file several times and puts all results into the `ParsedUnit`. The [resolver](symbol-resolver.md#places-of-files) chooses.

| Meaning | The text is read as if it stood |
|---|---|
| The unit itself | Outside of all declarations |
| `asSubfields` | Between `dcl-ds` and `end-ds` |
| `asParameters` | Between `dcl-pi` and `end-pi`, or `dcl-pr` and `end-pr` |
| `asConstants` | Between `dcl-enum` and `end-enum` |

- `asSubfields` and `asParameters` exist only if the file contains, outside of all its own declarations, a statement that can be a member, or if it contains only data structures and directives. `asConstants` also exists if a `dcl-c` stands there: in an enumeration it is one of its constants, everywhere else a constant of the program. All other files mean the same everywhere.
- All rules for members, damaged statements and missing end keywords apply as in a single file. A damaged subfield still gets its `SYNTAX_ERROR`.
- The declaration around the text begins and ends in the other file. An `end-ds` in the copybook that belongs to no `dcl-ds` there gets `SYNTAX_ERROR` and ends nothing.
- `nested` is the first data structure outside of all declarations of the file. It can stand in a data structure, but only [in some of them](#scopes). `structures` lists the readable data structures with their depth in this file. With both, the resolver checks the rules for nested structures [across files](symbol-resolver.md#nesting-across-files).
- `outside` is the first statement that cannot stand in another declaration, such as an assignment, a `dcl-s` or a `dcl-proc`. It is still analyzed as usual. With conditional directives, `outside` stays empty, because the branch with this statement may not count.
- A call has the mark `isDeclaration` if its statement is only a name followed by keywords of declarations. `total packed(11:2);` has it, `packed(11);` and `return packed(11);` do not.

### Tables

`dcl-f`, `extname` and `ext` create references of the type `REFERENCES` with the target kind `TABLE`. `allColumns` is always `true`, because the declaration does not show which columns are used. The location is the declaration itself, for a data structure only its first statement. `declaration` is the number of the data structure or file. Every readable `dcl-f` is a declaration of the kind `FILE`, also one for `WORKSTN` or `PRINTER`, which has no table, and one that is not supported.

**Native files.** A file on the `DISK` device, which is the default, has a [compile-time and a run-time name](analysis-pipeline.md#native-files). The references have this order; if both names are the same, there is only one.

| Declaration | References |
|---|---|
| `dcl-f CUSTOMERS;` | `CUSTOMERS` |
| `dcl-f CUSTOMERS extfile('SALES/CUSTHIST');` | `CUSTOMERS`, `CUSTHIST` with the qualifier `SALES` |
| `dcl-f CUST extdesc('CUSTOMERS');` | `CUSTOMERS`, `CUST` |
| `dcl-f CUST extdesc('CUSTOMERS') extfile(*extdesc);` | `CUSTOMERS` |
| `dcl-f REGIONS extfile(regionFile);` | `REGIONS`, symbol `REGIONFILE` |
| `dcl-f DATA disk(80);` | `DATA` |
| `dcl-f IMPORT disk(120) extfile(importFile);` | Symbol `IMPORTFILE` |

Every `DISK` declaration gets one `UNSUPPORTED_NATIVE_IO`. Files on `WORKSTN` and `PRINTER` devices create no references, and a diagnostic only with a [`handler`](#indirect-calls). `SEQ`, `SPECIAL`, `likefile` and `template` get `UNSUPPORTED_SYNTAX`.

**External data structures.** `dcl-ds row extname('SALES/CUSTOMERS');` refers to the table that describes the structure. The owner is the enclosing procedure or the program, never the structure. The structure itself is given separately, as the [declaration](data-model.md#intermediate-representation) of the reference, so that the resolver can ignore the references of duplicates.

With `ext` and without `extname`, [the name of the structure is that of the file](https://www.ibm.com/docs/api/v1/content/ssw_ibm_i_75/rzasd/dkwext.htm):

| Declaration | Reference |
|---|---|
| `dcl-ds customers ext;` | `CUSTOMERS` |
| `dcl-ds customers ext extname('CLIENTS');` | `CLIENTS` |
| `dcl-ds customers ext extname('');` | None, but `UNSUPPORTED_SYNTAX`: an unreadable `extname` is never replaced with the name of the structure |
| `dcl-ds *n ext;` | None, but `UNSUPPORTED_SYNTAX`: there is no name. The pages of IBM that were read do not mention this case |
| `dcl-ds customers qualified;` | None: the program itself describes the structure |

**Names** are read in the same way in `extfile`, `extdesc` and `extname`:

- A literal keeps its case. It can contain a library; `*LIBL` means that there is none.
- Any other name is a `SYMBOL`: a variable or a constant. The parser does not look it up, because it may be declared in a copybook. The resolver [takes the value of a constant](symbol-resolver.md#names-of-files), and reports `DYNAMIC_FILE` for a variable.
- Everything else, such as an expression or `'LIB/FILE(MEMBER)'`, gets `UNSUPPORTED_SYNTAX`. Names of the same declaration that can be read are kept.

### SQL

Every undamaged `SQL_BLOCK` is passed to the [SQL parser](sql-parser.md) together with its location and scope. The RPGLE parser adds the position of the block to the offsets of the references, so that they are sorted together with all others.

- SQL functions are never calls.
- `EXEC SQL INCLUDE` has the same [source](#includes) as `/copy`, and the same mark `unknownOwner`.
- In a procedure whose name cannot be read, other references are left out, but diagnostics such as `DYNAMIC_SQL` are kept.
- A block with a lexical error only gets the `SYNTAX_ERROR` of that error.

## Column-limited sources

Only `dcl-s`, `dcl-c`, `dcl-ds` and `dcl-pr` with their members, and directives, are [supported](analysis-pipeline.md#4-parse). All other statements, damaged or not, and fixed-format lines get one `UNSUPPORTED_SYNTAX` for each block of consecutive lines. Such lines also end an open declaration.

## Recovery after errors

### Damaged statements

A statement is damaged if it contains a [lexical error](lexer.md#errors), unbalanced parentheses or no semicolon. It gets exactly one `SYNTAX_ERROR`, no matter how many errors it contains. The location is the whole statement, and the message describes one problem: the first lexical error if there is one, otherwise the parentheses, otherwise the semicolon.

A lexical error belongs to the statement in which it **starts**. In the following line, the error reaches up to the end of the line, but the call is not damaged:

```rpgle
exec sql select 'broken; realCall();
```

A damaged statement ends at its semicolon. If the semicolon is missing, the first of the following conditions ends it.

| Next token | Condition |
|---|---|
| End of the file, SQL statement, fixed-format line | |
| [Keyword with a hyphen](lexer.md#keywords), such as `dcl-s` | On a new line. The end of a declaration, as in `dcl-pi *n` and `end-pi;`, belongs to the declaration |
| Name, special value or built-in function | On the line after a literal without a closing quote |

The last rule has two exceptions, because these lines clearly continue the damaged statement: they start with `and` or `or`, or they close a parenthesis that was open before the literal.

| Source | Result |
|---|---|
| `dcl-s amount packed(9:2;`<br>`dcl-s id int(10);` | `SYNTAX_ERROR` for line 1; line 2 is kept |
| `x = calculate(a));`<br>`realCall();` | `SYNTAX_ERROR` for line 1; line 2 is kept |
| `dcl-s x int(10)`<br>`dcl-s y char(3);` | `SYNTAX_ERROR` for line 1; line 2 is kept |
| `x = 'broken`<br>`realCall();` | `SYNTAX_ERROR` for line 1; line 2 is kept |
| `f('broken`<br>`  : a`<br>`  : b);` | One `SYNTAX_ERROR` for lines 1–3 |

### Damaged declarations

`x = 1` without a semicolon looks like a part of the next statement, but the form of a declaration is known. A declaration without a semicolon ends before the first line that starts with:

- a word that is not a keyword of declarations: `realCall();`
- any name that is followed by an assignment, a dot, a data type or the word of a predefined subfield: `value = 1;` or `value int(10);`
- a special value or a built-in function; for a constant, only after a complete value

The declaration gets `SYNTAX_ERROR`, and the remaining tokens become a separate statement.

A declaration also gets `SYNTAX_ERROR` if it has no name, contains anything but keywords and their parameters, or has a data type that is not [the first keyword](https://www.ibm.com/docs/en/ssw_ibm_i_75/rzasd/freesubfield.htm). For constants, two operands without an operator between them are an error.

**A damaged declaration is left out, with two exceptions.** Procedures, and data structures with subfields, are kept if their name can be read, because they own other declarations. If the name of a procedure or data structure cannot be read, everything inside is left out: its owner is not known.

**The next keyword is never the name.** If the name is missing, `end-proc`, `dcl-pi` and other [words with a hyphen](lexer.md#keywords) keep their meaning, on the same line or a later one. The end keyword ends the block as usual, and the code after it belongs to the program or copybook again. The declaration gets one `SYNTAX_ERROR`, and the end keyword gets none.

| Source | Result |
|---|---|
| `dcl-proc`<br>`end-proc;`<br>`total();` | `SYNTAX_ERROR` for line 1; no procedure; the call belongs to the program |
| `dcl-ds`<br>`end-ds;` | `SYNTAX_ERROR` for lines 1–2; no data structure |
| `dcl-proc`<br>`dcl-pi *n end-pi;`<br>`end-proc;` | `SYNTAX_ERROR` for line 1; everything inside is left out |
| `dcl-proc total end-proc;` | `SYNTAX_ERROR` for the missing semicolon; `TOTAL` is kept and ends here |

**A name in an expression is not the name of the declaration.** The name can stand on the next line. If it is followed there by an opening parenthesis, an assignment or a dot, it belongs to a call or an assignment, and the declaration has no name. Blanks, comments, line breaks and unexpected characters in between do not matter. For constants, [another rule](#constants-with-a-value-in-parentheses) applies to the parenthesis.

| Source | Result |
|---|---|
| `dcl-proc`<br>`  helper();`<br>`end-proc;` | `SYNTAX_ERROR` for lines 1–2; no procedure `HELPER`, so a real one with this name is kept; everything inside is left out |
| `dcl-proc`<br>`  helper export;`<br>`end-proc;` | Procedure `HELPER` |
| `dcl-proc helper();`<br>`end-proc;` | `SYNTAX_ERROR`; the name on the line of the keyword is kept |

A statement such as `return;` after `dcl-proc` remains ambiguous and is treated as a procedure declaration with the name `RETURN`.

#### Constants with a value in parentheses

Only the value of a constant can begin with a parenthesis. It belongs to the value if a blank, a comment or a line break separates it from the name. If it directly follows the name, the code can be a call with a missing name or semicolon before it: there is no constant, and the declaration gets `SYNTAX_ERROR`.

A value contains no list of arguments. A colon can only stand inside the parentheses of a function, as in `(%size(row : *all))`, or in a literal. This is the same for `const(...)`. With any other colon there is no constant, and the declaration gets `SYNTAX_ERROR`.

If the name does not stand on the line of `dcl-c`, the text can still be a damaged `dcl-c` and a call after it: `helper (1);` is both. The parser looks for signs of another statement:

- a parenthesis directly after the name, or colons between several arguments
- a call inside the parentheses, which would be lost
- an [operation code](#calls) in place of the name
- an assignment

With one of them the declaration has no name and gets `SYNTAX_ERROR`. Without them the parser cannot decide. It keeps the constant with `mayBeCall`, and the resolver ignores it wherever it [would hide a procedure or prototype](symbol-resolver.md#constants-that-can-be-calls).

| Source | Result |
|---|---|
| `dcl-c K (1);`<br>`dcl-c` and `K (1);` on the next line<br>`dcl-c K` and `(1);` on the next line | Constant `K` |
| `dcl-c K ('ABC');` | Constant `K`. Its value is not known, because this is an expression |
| `dcl-c K (%size(row : *all));` | Constant `K` |
| `dcl-c K (1:2);`<br>`dcl-c K const(1:2);`<br>`dcl-c` and `helper (1:2);` on the next line | `SYNTAX_ERROR`: a list of arguments is no value |
| `dcl-c K ();`<br>`dcl-c K const();` | `SYNTAX_ERROR`: empty parentheses are no value |
| `dcl-c K(1);`<br>`dcl-c` and `helper(1);` on the next line | `SYNTAX_ERROR`, no constant |
| `dcl-c` and `helper (1).x = 2;` on the next line | `SYNTAX_ERROR`: an assignment |
| `dcl-c` and `if (x);` on the next line | `SYNTAX_ERROR`: an operation code |
| `dcl-c` and `helper (isValid(x));` on the next line | `SYNTAX_ERROR`: a call inside |
| `dcl-c K (isValid(x));` | Constant `K` with an unknown value: the name stands next to `dcl-c` |

This rule is a decision of LegacyScope and not one of the language. [The documentation of IBM](https://www.ibm.com/docs/en/i/7.5.0?topic=statement-free-form-named-constant-definition) shows values with and without `const(...)`, but neither shows nor excludes one that begins with a parenthesis. We have not tried whether a compiler accepts it.

The rule cannot exclude every mistake. After a damaged `dcl-c`, a single call such as `helper (1);` becomes a constant if no procedure or prototype `HELPER` is visible. No dependency can be created without a declaration, but this call gets no `UNKNOWN_SYMBOL`. In the other direction, a real constant is ignored where a procedure or prototype with its name is visible.

#### Ends after an open parenthesis

**An open parenthesis does not hide the end of a declaration.** If `end-proc;` or `end-proc total;` starts a line while a parenthesis is open, the statement ends before it and gets the `SYNTAX_ERROR` for the missing parenthesis. This applies to all statements, for example `dcl-proc total export(`, `dcl-s x char(` and `y = fn(`. If the parenthesis is closed, as in `y = fn(` and `end-proc);`, the code is a valid subtraction.

`end-ds`, `end-pr`, `end-pi` and `end-enum` follow the same rule, for example `end-ds customer;` after `code char(`. The damaged subfield, parameter or constant is left out, and the declaration around it ends there. What follows belongs to the file or procedure: a `dcl-c` after `end-enum;` is a constant of its own and not one of the enumeration.

If the header itself is damaged, as in `dcl-ds customer dim(` and `end-ds;`, the end belongs to it. The declaration has no members and is left out.

On one line, a declaration or damaged text ends before `end-proc`, and before a keyword that directly follows its own. Any other keyword on the same line, as in `dcl-pr total end-ds;`, makes the declaration malformed.

### Missing semicolons

All other statements are only checked for a missing semicolon. Such a statement ends before the first line that clearly starts another one. It gets `SYNTAX_ERROR` and is left out, and the statement after it is kept.

The first word determines which recovery rules apply.

| Statement | Ends before a line that starts with |
|---|---|
| Assignment, call, `if`, `return` and other statements with an expression | A name or built-in function after a complete operand, except `and`, `or`, `in` and, in a `for` statement, `to`, `downto` and `by` |
| Statements with a list of operands, such as `chain`, `read`, `dsply` and `on-error` | An operation code, the target of an assignment, or a call without arguments |
| `else`, `endif`, `monitor` and others without operands | Anything |
| `ctl-opt` | Anything but a [keyword](https://www.ibm.com/docs/en/ssw_ibm_i_75/rzasd/cskw.htm) of this statement. `dcl-f` follows the same rule with [its own keywords](https://www.ibm.com/docs/en/ssw_ibm_i_75/rzasd/fdkw.htm) |

The first operand can always stand on the next line. An assignment to an indicator, such as `*inlr = *on;`, ends every statement.

| Source | Result |
|---|---|
| `x = total()`<br>`printInvoice();` | `SYNTAX_ERROR` for line 1; the call in line 2 is kept |
| `if isValid(id)`<br>`  and hasAccess(user);` | One statement, two calls |
| `return`<br>`total();` | One statement: line 2 can be the returned value |

### Missing end keywords

| Open block | Ends before |
|---|---|
| `dcl-proc` | The next `dcl-proc`, or the end of the file |
| `dcl-pi`, `dcl-pr`, `dcl-ds` | The first statement that cannot be a member: any other keyword with a hyphen, SQL, an operation code, a call, an assignment, a fixed-format line; or the end of the file |

- The block gets one `SYNTAX_ERROR`, located at its first statement, unless that statement is damaged and already has one.
- The procedure ends with its last statement. Directives and comments after that do not count.
- An end keyword also ends the blocks inside its own. `end-proc` therefore ends an open `dcl-ds` of the procedure.
- An end keyword without an open block of its kind gets `SYNTAX_ERROR` and ends nothing. `dcl-subf` and `dcl-parm` in the wrong place also get one.
- A damaged subfield or parameter does not end its block. A statement with a lexical error, unbalanced parentheses or no semicolon proves nothing, so it only ends a block if it is SQL or starts with a keyword with a hyphen. A statement that starts like no other one, such as `5 int(10);`, is a damaged member, too.

| Source | Result |
|---|---|
| `dcl-s amount packed(11:2)`<br>`realCall();` | `SYNTAX_ERROR` for line 1; the call is kept |
| `dcl-proc first;`<br>`realCall();`<br>`dcl-proc second;`<br>`end-proc;` | `FIRST` has lines 1–2 and a `SYNTAX_ERROR`; `SECOND` has lines 3–4 |
| `dcl-ds row;`<br>`  ?bad int(10);`<br>`  good char(9);`<br>`end-ds;` | `SYNTAX_ERROR` for line 2; `GOOD` belongs to `ROW` |
| `dcl-ds row;`<br>`  id int(10);`<br>`dcl-s total int(10);` | `SYNTAX_ERROR` for line 1; `ID` belongs to `ROW` and `TOTAL` to the file |

## Limitations

- **A missing semicolon is not always noticed.** The [rules](#missing-semicolons) only separate statements if there is no doubt. Otherwise two statements become one, without a diagnostic. No call is lost, but its location contains both. This concerns:
  - lines after an operator or after a word that needs an operand: `x =` and `y = 2;`
  - lines after `return`, unless they start with an operation code
  - calls with arguments after a list of operands: `read ORDERS` and `process(id);`
  - the operation code `in` after an expression
  - statements on the same line, except as described under [damaged declarations](#damaged-declarations)
- **Calls without parentheses.** [Free-form calls need them](https://www.ibm.com/docs/en/ssw_ibm_i_75/rzasd/zzcallp.htm), so `callp process;` is not found.
- **Procedures that are passed on.** Which procedure or program an [indirect call](#indirect-calls) reaches is not analyzed, even if its name is a literal. One `%paddr` anywhere in the project is enough for `complete: false`. `pgmname` of a `SPECIAL` file is covered by the `UNSUPPORTED_SYNTAX` of the file.
- **Conditional branches with their own blocks.** If two branches both contain a `dcl-proc` or `dcl-pr` that is closed after `/endif`, the first one gets a `SYNTAX_ERROR` although the code is valid.
- **Missing `end-ds` of a qualified structure.** A `dcl-ds` after it is taken as nested, so its scope contains the name of the open structure, up to the next statement that ends both.
- **Keywords are not checked further.** Combinations that a compiler rejects, and invalid parameters, are accepted.
- **Predefined subfields are not checked against their structure.** `*opcode` is accepted in any data structure, not only in one that `infds` of a `dcl-f` names, because both can be in different copybooks. Words of the program status and of a file information data structure are not told apart.
- **SQL in declarations.** An SQL statement [ends](#missing-end-keywords) an open data structure, interface or prototype, also `EXEC SQL INCLUDE`. Only `/copy` and `/include` can bring in members.
- **`*inlr` after a missing semicolon.** The lexer reads the asterisk as a multiplication, so the statement contains `*` and `inlr` as two tokens.
- **Conditional branches with their own parentheses.** If two branches of one statement each contain its closing parenthesis, the statement gets a `SYNTAX_ERROR` although it is valid.
- **Lost end of a literal.** If a damaged literal is followed by a line that looks like a statement but is not one, such as `dim(5);`, this line becomes a statement.
- **Operator directly before the end of a procedure.** `y = 1 +` and `end-proc;` on the next line are a valid subtraction of the variables `end` and `proc`, so the procedure does not end there. The same applies if a directive stands between `end-proc` and its semicolon.
- **Damage directly before a declaration.** After an operator or an opening parenthesis, as in `x =`, a line that starts with `dcl-*` can also be a subtraction. It is recognized as a declaration if a name follows, on the same line or after blank lines and comments. Otherwise it belongs to the statement before it, possibly without a diagnostic. This concerns:
  - declarations without a name, such as `dcl-ds *n;`
  - the names `and`, `or`, `to`, `downto` and `by`, in any case, because these words can follow a subtraction
  - a directive between the keyword and the name
