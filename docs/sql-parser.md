# Embedded SQL Parser

The package `internal/parser/sql` finds the tables and columns that an embedded SQL statement uses. It knows nothing about the language around the statement, so other parsers can use it, too. The [RPGLE parser](rpgle-parser.md#sql) calls it for every `SQL_BLOCK` of the [lexer](lexer.md#embedded-sql).

It is not an SQL compiler. It reads a statement as far as needed to say reliably which names are tables and columns. Everything it cannot read gets a [diagnostic](#diagnostics).

## Contract

```go
type Reference struct {
	model.Reference
	Offset int // of the name in the text of the statement, in bytes
}

func Parse(text string, location model.SourceLocation, scope []string) ([]Reference, *model.Diagnostic)
```

- The text is one statement. `EXEC SQL` at its start and the semicolon at its end can be left out. Any text is accepted.
- `location` and `scope` are those of the statement. All references have them, because the whole statement is the [evidence](data-model.md#dependency).
- References have the order in which their names stand in the text. Repeated ones are all kept. The offset of `SALES.ORDERS` is that of `ORDERS`.
- The result is either a list of references or one diagnostic, never both.
- `Parse` opens no files, resolves no names against other files and reports no `AMBIGUOUS_REFERENCE`. That is the [resolver's](analysis-pipeline.md#6-resolve-references) work.

## Statements

| Statement | Result |
|---|---|
| `SELECT`, with or without `INTO` | [References](#references) |
| `DECLARE` a cursor for a `SELECT` | The same as for the `SELECT` |
| `INSERT`, `UPDATE`, `DELETE` | References |
| `INCLUDE name` | `INCLUDES` with the pattern `NAME.*` in the directory of the source |
| `INCLUDE SQLCA`, `INCLUDE SQLDA` | Ignored: these are built-in structures, not files |
| `PREPARE`, `EXECUTE IMMEDIATE` | `DYNAMIC_SQL`, even if the text is a literal |
| `CLOSE`, `COMMIT`, `EXECUTE`, `FETCH`, `OPEN`, `ROLLBACK` | Ignored. They consist of words, numbers and host variables. Anything else in them is a `SYNTAX_ERROR`: most likely a semicolon is missing and RPGLE code follows |
| `DECLARE` a cursor for a prepared statement, `DECLARE ... STATEMENT`, `DECLARE ... VARIABLE` | Ignored |
| `ALLOCATE`, `ASSOCIATE`, `BEGIN DECLARE SECTION`, `CONNECT`, `DEALLOCATE`, `DESCRIBE`, `DISCONNECT`, `END`, `FREE`, `GET`, `HOLD`, `RELEASE`, `RESIGNAL`, `SAVEPOINT`, `SET`, `SIGNAL`, `VALUES`, `WHENEVER` | Ignored, because they name no table. With a subquery they get `UNSUPPORTED_SQL` |
| Everything else, such as `MERGE`, `CALL` and DDL | `UNSUPPORTED_SQL` |

## References

| Place | Table | Columns |
|---|---|---|
| Select list | | `READS` |
| `FROM`, `JOIN` | `READS` | |
| `ON`, `WHERE`, `GROUP BY`, `HAVING`, `ORDER BY`, `FOR UPDATE OF` | | `REFERENCES` |
| `INSERT INTO` | `WRITES` | `WRITES` in the list of columns |
| `UPDATE ... SET` | `UPDATES` | `UPDATES` before `=`, `READS` after it |
| `DELETE FROM` | `DELETES` | |

`AllColumns` is `true` for a table if columns may be used that the statement does not name:

| Source | Tables |
|---|---|
| `SELECT *` | All tables of the query |
| `SELECT C.*` | Only the table `C` stands for |
| `INSERT` without a list of columns | The target |
| `UPDATE ... SET ROW = ...` | The target |

`COUNT(*)` uses no columns.

### Tables of a column

`CandidateTables` contains every table that can own the column, in the order of the statement and without repetitions.

- Without a qualifier, these are all tables of the query, or the target of `UPDATE`, `DELETE` or the list of columns of `INSERT`. The target of `INSERT` never owns columns of the `SELECT` that supplies the rows.
- A qualifier is a correlation name or, for tables without one, the name of the table. Correlation names are replaced with the names of their tables.
- For `FROM SALES.ORDERS`, both `ORDERS.ID` and `SALES.ORDERS.ID` are understood. The first form is the one of [system naming](https://www.ibm.com/docs/en/ssw_ibm_i_75/db2/rbafztdjm.htm).
- A qualifier that is no table of the statement can be a schema with a global variable, or a mistake. The statement gets `UNSUPPORTED_SQL`.

### What is not a column

- Host variables with their subfields and indicators: `:customer.id:nulls`
- Literals, also `X'00'` and `DATE '2025-01-31'`, and everything in comments
- Names of functions, cursors and data types
- [Special registers](https://www.ibm.com/docs/en/ssw_ibm_i_75/db2/rbafzspecreg.htm), such as `CURRENT DATE` and `USER`, and units such as `DAYS`
- [Keywords as arguments](#keywords-as-arguments): `CHAR(D, ISO)`, `TRIM(BOTH ' ' FROM A)`, `EXTRACT(YEAR FROM D)`
- Sequences: `NEXT VALUE FOR LIB.SEQ`, `PREVIOUS VALUE FOR LIB.SEQ`, their short forms `NEXTVAL FOR` and `PREVVAL FOR`, and `LIB.SEQ.NEXTVAL`. A sequence creates no reference
- Tables as arguments: `RRN(C)`
- In `ORDER BY`, a name without a qualifier that the select list gives to a result, as in `SELECT A + 1 AS TOTAL ... ORDER BY TOTAL`
- Names in the values of `INSERT` and in counts of rows. No table can own them, so they are global variables

### Keywords as arguments

These words are keywords only as the given argument of the given function. Everywhere else, as in `COALESCE(PRICE, OCTETS)`, they are names of columns.

| Words | Function and position of the argument |
|---|---|
| `EUR`, `ISO`, `JIS`, `LOCAL`, `USA` | 2: `CHAR`, `VARCHAR`, `GRAPHIC`, `VARGRAPHIC`, `NCHAR`, `NVARCHAR` |
| `B`, `BOTH`, `L`, `LEADING`, `T`, `TRAILING` | 2: `STRIP`; before the first argument of `TRIM` |
| `CODEUNITS16`, `CODEUNITS32`, `OCTETS` | 2: `CHAR_LENGTH`, `CHARACTER_LENGTH`, `LENGTH`<br>3: `LEFT`, `RIGHT`, `STRLEFT`, `STRRIGHT`, `POSITION`<br>4: `SUBSTRING`, `LOCATE`<br>5: `LOCATE_IN_STRING`, `INSTR`, `INSERT`, `OVERLAY`, `REGEXP_COUNT`, `REGEXP_LIKE`<br>7: `REGEXP_REPLACE`, `REGEXP_SUBSTR`<br>8: `REGEXP_INSTR` |

The units of strings come from [Db2 for other systems](https://www.ibm.com/docs/en/db2/11.5.x?topic=functions-substring). [Db2 for i](https://www.ibm.com/docs/en/i/7.5.0?topic=functions-substring) does not describe them. They follow all arguments that the function has on IBM i, so they cannot hide a column there: in `SUBSTRING(A, 1, OCTETS)`, `OCTETS` is a column.

### Expressions with two meanings

`NEXTVAL` and `PREVVAL` can be the short form of a sequence or the name of a column. The same is true for a `FOR` after them:

| Source | Meaning |
|---|---|
| `NEXTVAL FOR SEQ` | A sequence, as `NEXT VALUE FOR SEQ` |
| `WHERE A = NEXTVAL FOR UPDATE`, also `ORDER BY` and `FOR READ ONLY` | A column and the next clause. A sequence with the name `UPDATE` or `READ` is recognized everywhere else, as in `SELECT NEXTVAL FOR UPDATE FROM T`, and in parentheses |
| `SUBSTRING(A FROM NEXTVAL FOR SEQ FOR 2)` | A sequence, because the length has a `FOR` of its own |
| `SUBSTRING(A FROM NEXTVAL FOR B)` | A column, and `B` is the length |

`OVERLAY` follows the same rules as `SUBSTRING`. A `FOR` counts for the length if it stands in the same parentheses and cannot belong to another sequence.

A unit of time, such as `YEAR` or `DAYS`, can be a part of a [duration](https://www.ibm.com/docs/en/i/7.5.0?topic=expressions-datetime-operands-durations) or the name of a result without `AS`:

| Source | Meaning |
|---|---|
| `SELECT HIREDATE + 1 YEAR` | A duration, because `+` or `-` stands before its number. The result has no name |
| `SELECT A YEAR`, `SELECT (A + B) YEAR`, `SELECT A * B YEAR` | The name of the result |
| `SELECT A + B YEAR` | A duration. The types of the columns are not known |
| `SELECT A + 1 YEAR YEAR` | A duration and the name of the result |

## Names

| Source | Schema | Name |
|---|---|---|
| `orders` | | `ORDERS` |
| `sales.orders`, `sales/orders` | `SALES` | `ORDERS` |
| `"SALES.ORDERS"` | | `SALES.ORDERS` |
| `"CustomerName"` | | `CustomerName` |
| `"A""B"` | | `A"B` |

Ordinary names are stored in upper case. Delimited names keep their case and are never keywords, so `CLIENT "USERID"` is the column `CLIENT` with a new name, and not a special register. In expressions, `/` is always a division.

## Diagnostics

| Code | Reason |
|---|---|
| `DYNAMIC_SQL` | The text of the statement is known only when the program runs |
| `UNSUPPORTED_SQL` | The statement, or a part of it, is outside of the [scope](mvp-scope.md#supported-constructs) |
| `SYNTAX_ERROR` | A supported statement is damaged |

A statement gets one diagnostic at most: the one for the first problem. It then creates no references at all. Statements before and after it are not affected. If the lexer has already found an error in a statement, the RPGLE parser reports that error, and the statement never gets here.

These parts of otherwise supported statements get `UNSUPPORTED_SQL`:

- subqueries, `WITH` before a query, `UNION`, `EXCEPT`, `INTERSECT`, queries in parentheses and hierarchical queries
- table functions, `LATERAL`, `USING` and `NATURAL` in joins, `TABLESAMPLE`, tables at an earlier time, new names for the columns of a table, and tables on other systems, such as `DB.SALES.ORDERS`
- functions that start with `XML` or `JSON_`, `ON OVERFLOW` and arguments with names, as in `F(A => 1)`
- `INCLUDE` with a path in quotes or in the form `LIB/FILE(MEMBER)`

## How it works

1. **Tokens.** The text is split into names, literals, numbers and symbols. Comments are left out. Literals and comments end at the same places as in the lexer.
2. **Clauses.** Each statement is read clause by clause.
3. **Expressions.** Operands and operators take turns. Open parentheses, functions and `CASE` are kept in a list and not on the call stack, so no nesting is too deep.
4. **Columns.** At the end of a query its tables are known, and every column gets its candidates. Columns with the same candidates share one list. Treat it as read-only.

The time grows in proportion to the length of the text and the number of references. This is checked by [`TestPerformanceRepetitions`](testing.md#performance) and, for the tokens alone, by `BenchmarkSQLManyQuotedTokens`.

## Limitations

- Every name in an expression that is not listed [above](#what-is-not-a-column) is taken for a column. A global variable without a schema looks the same.
- Some expressions have [two meanings](#expressions-with-two-meanings), and the rules there can choose the wrong one.
- With system naming, `LIB/FUNCTION(A)` in an expression is read as a division, so `LIB` is taken for a column.
- `ORDER BY A + 1` uses the result with the name `A` if there is one, and not a column of the same name.
- Some mistakes that a compiler finds are not reported, such as a wrong order of the last clauses or `BETWEEN` without `AND`. They create no references to names that are not in the statement.
- A missing comma between two columns, as in `SELECT NAME STATUS`, cannot be noticed: `STATUS` is then the name of the result.
- `ROW CHANGE TIMESTAMP FOR` and other rare expressions get a `SYNTAX_ERROR`, although they are correct.
- Functions, triggers and views are not followed. A statement such as `SET :total = MYLIB.TOTAL(:id)` creates no reference.
- In column-limited sources, SQL is [not supported](rpgle-parser.md#column-limited-sources).
