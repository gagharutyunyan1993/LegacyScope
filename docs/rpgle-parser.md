# RPGLE Parser

The package `internal/parser/rpgle` turns the tokens of the [lexer](lexer.md) into the [intermediate representation](data-model.md#intermediate-representation). It is built in steps. This document describes the first one, the **statement splitter**. It is internal: the parser has no public contract yet and is not connected to the command line.

## Responsibilities

| The splitter does | Later steps do |
|---|---|
| Group tokens into statements | Recognize declarations, calls and scopes |
| Report damaged statements and set them apart | Report a missing `end-proc` |
| Report fixed-format lines and conditional directives | Report free-form code that is not supported in column-limited files |
| Keep SQL statements and directives whole | Read SQL, resolve `/copy` |

It decides nothing about the meaning of a statement, reads no other files and creates no dependencies.

## Statements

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

- Every token except `EOF` belongs to exactly one statement, and the tokens are not changed.
- Statements are sorted by their first token.
- `Location` has the physical lines of the first and last token. The exact range in the text is from the start of the first token to the end of the last one.
- `Tokens` is a part of the lexer result, not a copy. The only exception is a statement with a directive inside.

Comments, blank lines and the end of the file create no statements. A single semicolon is a statement without content.

## Splitting rules

An RPGLE statement ends at its semicolon. Semicolons in literals, comments and SQL are not separate tokens, so they need no special rule.

A directive is always a statement of its own, even if it lies inside another statement. That statement then comes first and contains all other tokens:

| Source | Statements |
|---|---|
| `x = a`<br>`/if defined(B)`<br>`+ b`<br>`/endif`<br>`;` | `x = a + b ;`<br>`/if defined(B)`<br>`/endif` |

Conditional directives are [not evaluated](analysis-pipeline.md#4-parse), so a statement contains the tokens of all its branches. The file gets one `CONDITIONAL_COMPILATION`, located at the first such directive.

Every block of consecutive fixed-format lines gets one `UNSUPPORTED_SYNTAX`. Blank lines, comments, directives and free-form code divide blocks.

## Names and literals

Tokens keep their original spelling. The lexer provides the values, so the rules for continued text exist only once:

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

## Recovery after errors

A statement is damaged if it contains a [lexical error](lexer.md#errors), unbalanced parentheses or no semicolon. It gets exactly one `SYNTAX_ERROR`, no matter how many errors it contains. The location is the whole statement, and the message describes one problem: the first lexical error if there is one, otherwise the parentheses, otherwise the semicolon.

A lexical error belongs to the statement in which it **starts**. In the following line, the error reaches up to the end of the line, but the call is not damaged:

```rpgle
exec sql select 'broken; realCall();
```

A damaged statement ends at its semicolon. Without one, it ends before the first of these:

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

## Limitations

- **A missing semicolon is not always noticed.** `x = 1` followed by the line `y = 2;` becomes one statement without a diagnostic, because names can follow each other in valid statements, such as `dsply text reply;`. Later steps know the form of each statement and have to report it.
- **Conditional branches with their own parentheses.** If two branches of one statement each contain its closing parenthesis, the statement gets a `SYNTAX_ERROR` although it is valid.
- **Lost end of a literal.** If a damaged literal is followed by a line that looks like a statement but is not one, such as `dim(5);`, this line becomes a statement.
- **Damage directly before a declaration.** After an operator or an opening parenthesis, as in `x =`, a line that starts with `dcl-*` can also be a subtraction. It is recognized as a declaration if a name follows, on the same line or after blank lines and comments. Otherwise it belongs to the statement before it, possibly without a diagnostic. This concerns:
  - declarations without a name, such as `dcl-ds *n;`
  - the names `and`, `or`, `to`, `downto` and `by`, in any case, because these words can follow a subtraction
  - a directive between the keyword and the name
