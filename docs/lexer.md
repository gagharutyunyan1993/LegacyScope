# Lexer

The `internal/lexer` package tokenizes RPGLE source text and records exact positions. The [parser](architecture.md#parsers) interprets names, declarations and calls.

## Contract

```go
func Tokenize(source string) Result
func DetectFormat(source string) Format

func (r Result) Name(token Token) string
func (r Result) Literal(token Token) (prefix, text string)
```

| Field of `Result` | Description |
|---|---|
| `Format` | `FULLY_FREE` or `COLUMN_LIMITED` |
| `Tokens` | In source order; the last one is `EOF` and there is no other |
| `Errors` | Damaged places, sorted by position |

The input is the text that the [source scanner](analysis-pipeline.md#3-read-source) returns: UTF-8 without a byte order mark, with LF line endings. `Tokenize` never fails. It accepts any text and reports what it cannot recognize.

For every token, `source[Start.Offset:End.Offset] == Lexeme`. Tokens do not overlap, and only `EOF` is empty. In fully free sources, everything outside the tokens is blank space, a comment or [compile-time data](#directives).

### Positions

| Field | Meaning |
|---|---|
| `Offset` | Byte offset in the text, starting at 0 |
| `Line` | Physical line, starting at 1 |
| `Column` | Unicode character in the line, starting at 1 |

`Start` is the first character of a token and `End` is the position after its last character. A tab counts as one character, including when interpreting column positions.

Line breaks have no separate tokens. `Start.Line` and `End.Line` identify their line positions.

## Tokens

| Kind | Examples | Notes |
|---|---|---|
| `IDENTIFIER` | `total`, `packed`, `if` | Also operation codes, types and keywords without a hyphen, because RPGLE does not reserve them |
| `KEYWORD` | `dcl-s`, `end-proc`, `on-error` | Words with a hyphen, see [below](#keywords) |
| `NUMBER` | `11`, `0.20`, `.5`, `1,5`, `1.2E-3` | Without a sign. Never converted |
| `STRING` | `'a;b'`, `D'2025-01-31'` | With its quotes and prefix (`X`, `G`, `U`, `D`, `T`, `Z`) |
| `BUILTIN` | `%char` | Built-in function with its percent sign |
| `SPECIAL_VALUE` | `*on`, `*inlr`, `*ymd&` | See [below](#special-values) |
| `DIRECTIVE` | `**FREE`, `/copy A,B` | The whole directive with its arguments |
| `SQL_BLOCK` | `exec sql commit;` | The whole statement, see [below](#embedded-sql) |
| `FIXED_LINE` | `D rate   5P 3` | Unsupported line of a column-limited source |
| `INVALID` | `'no end`, `?` | Damaged text; there is an error with the same position |
| `EOF` | | End of the text |

| Punctuation and operators | Kinds |
|---|---|
| `(` `)` `,` `:` `;` `.` | `LPAREN`, `RPAREN`, `COMMA`, `COLON`, `SEMICOLON`, `DOT` |
| `+` `-` `*` `/` `**` | `PLUS`, `MINUS`, `MULTIPLY`, `DIVIDE`, `POWER` |
| `=` `<>` `<` `>` `<=` `>=` | `EQUAL`, `NOT_EQUAL`, `LESS`, `GREATER`, `LESS_EQUAL`, `GREATER_EQUAL` |
| `+=` `-=` `*=` `/=` `**=` | `PLUS_ASSIGN`, `MINUS_ASSIGN`, `MULTIPLY_ASSIGN`, `DIVIDE_ASSIGN`, `POWER_ASSIGN` |

Comments (`//`) produce no tokens.

Lexemes keep their original spelling. Upper case, removing quotes and joining continued text are not part of tokenizing. `Name` and `Literal` do the last two on request.

A name that is split with `...` means the same as the joined name. This also holds for the words of the language: `an...` and `d` on the next line are the operator `and`. The lexer joins such a name once, while reading it, and uses the joined name for its own decisions, such as whether `*` starts a special value. The lexeme and the positions stay those of the source. This is a rule of LegacyScope; it is not verified that the compiler accepts every such split.

### Keywords

Only words with a hyphen are keywords, because without a rule they would look like subtractions:

| Group | Words |
|---|---|
| Declarations | `ctl-opt`, `dcl-s`, `dcl-c`, `dcl-ds`, `dcl-pr`, `dcl-pi`, `dcl-f`, `dcl-proc`, `dcl-subf`, `dcl-parm`, `dcl-enum`, `end-ds`, `end-pr`, `end-pi`, `end-proc`, `end-enum` |
| Operation codes | `on-error`, `on-excp`, `on-exit`, `eval-corr`, `for-each`, `data-into`, `data-gen`, `xml-into`, `xml-sax`, `snd-msg` |

They are recognized in these places:

- where a statement starts
- at the start of a line if the statement before has no semicolon
- directly after another word of the group "Declarations", on the same line or a later one. Only a name can follow there, so in `dcl-proc` and `end-proc;` on the next line the name is missing, and `end` is not the name. Comments, directives and unexpected characters between the two words do not matter
- for `end-*`, at the end of a declaration such as `dcl-pi *n end-pi;`
- for `end-proc` and `end-ds` at the start of a line, if a parenthesis of the statement is open and only a semicolon, or one name and a semicolon, follows. In `y = f(` and `end-proc;` on the next line, or in `code char(` and `end-ds;`, a subtraction is impossible, because the parenthesis would never be closed. The other `end-*` words have [no such rule yet](mvp-scope.md#to-be-corrected-before-010). Blank lines and comments do not matter, but a directive in between does

Apart from that, after an operator or an opening parenthesis only a `dcl-*` word at the start of a line that is followed by a name shows that a new statement starts. The name can also stand on a later line, after blank lines and comments. The words `and`, `or`, `to`, `downto` and `by` are not taken for names here, because they can follow a subtraction. A name that is [continued](#continued-text) on the next line is compared as a whole.

Everywhere else, as in `x = end-ds;`, or in `y = 1 +` and `end-proc;` on the next line, the result is a subtraction. `end`, `dcl` and `on` alone are ordinary names: `dcl-proc end;` declares the procedure `END`.

### Special values

An asterisk that is followed directly by a name is a special value if an operand is expected, and a multiplication otherwise:

| Code | Result |
|---|---|
| `x = price *rate;`, `x = price*rate;` | Multiplication, because `price` is an operand |
| `*inlr = *on;`, `usage(*input)` | Special values |
| `return *on;`, `setll *start ORDERS;` | Special value: a statement never starts with a multiplication, so the first word is an operation code |
| `a and *in01`, `for i = 1 to *month;` | Special value after `and`, `or`, `not`, and in a `for` statement after `to`, `downto`, `by` |
| `test(de) *iso value;` | Special value after an operation extender |

### Continued text

A literal continues on a later line after `+` or `-` at the end of a line, and a name after `...`. This follows the [continuation rules](https://www.ibm.com/docs/en/i/7.5.0?topic=entries-continuation-rules) of RPGLE. Only blank lines and comments can stand between the two parts.

The resulting token includes all text between the first and last parts, including line breaks, blank lines and comments. `Result.Name` and `Result.Literal` return the value [without them](rpgle-parser.md#names-and-literals). After `+`, the value goes on with the first nonblank character of the line, and after `-` with its first character. In column-limited source, that is column 8.

IBM does not say what `//` at the start of a line means between two parts of a literal. These rules apply in both formats:

| Text | Result |
|---|---|
| `//` as the first text of a line between the parts | Comment, because comment lines are allowed there |
| `//` after other text of the literal, as in `'abc // def +` | Part of the literal, as [documented](https://www.ibm.com/docs/en/ssw_ibm_i_75/rzasd/freestmt.htm) |
| `//` after `...` | Comment |

A continuation is damaged if no line with code follows. The text before it is then handled as if it had no continuation: a literal is [unterminated](#errors), and the dots after a name become `DOT` tokens. It is also damaged in these cases, so that the statement on the next line is not lost:

| Next line | Applies to |
|---|---|
| Fixed-format line or compile-time data | Names and literals |
| Directive | Names, and in column-limited sources also literals |
| Starts with `EXEC SQL`, `dcl-*` or `end-*` | Names. Literals only if the line contains complete pairs of quotes |
| The closing quote is directly followed by a name or digit, as in `y = 'c';` | RPGLE literals. The words `and` and `or` are allowed there |

## Source formats

A source is fully free-form if its first line is `**FREE`, in any case, starting in column 1 and followed only by blanks. All other sources, including empty ones, are column-limited.

**Fully free-form.** Every column contains code.

**Column-limited.** Only as much is supported as [copybooks need](analysis-pipeline.md#4-parse). Each line is classified by the first rule that applies:

| Line | Result |
|---|---|
| Starts with `**` as described under [directives](#directives) | End of the code |
| Blank in columns 6–80 | Skipped |
| `*` in column 7, or `//` as the first text from column 6 on | Comment, skipped |
| A known directive as the first text from column 7 on | `DIRECTIVE` |
| Blank in columns 6 and 7 | Columns 8–80 are tokenized as free-form code |
| Anything else | One `FIXED_LINE` from the first text in column 6 or later up to column 80 |

Columns 1–5 and everything after column 80 are ignored. A statement, continued literal or SQL statement can span several lines; the lexeme of a token that does so also contains the ignored columns between its parts.

The parser reports `UNSUPPORTED_SYNTAX` for the fixed-format lines. Lines with consecutive numbers form one block.

### Directives

A directive takes a whole line and needs no semicolon. A line is a directive if its first word is one of these: `/copy`, `/include`, `/if`, `/elseif`, `/else`, `/endif`, `/define`, `/undefine`, `/eof`, `/free`, `/end-free`, `/set`, `/restore`, `/overload`, `/charcount`, `/title`, `/eject`, `/space`. The word ends at a blank or at the end of the line. Other lines that start with `/` continue a division.

A comment after a directive is not part of the token if there is a blank before `//`. Text in single or double quotes contains no comment: `/copy "team //docs/a.rpgleinc"` is one token. A quote that is not closed reaches to the end of the line. Conditional directives are not evaluated.

**Compile-time data.** A line that starts in column 1 with `**CTDATA`, `**FTRANS`, `**ALTSEQ` or `**` and a blank ends the code. It becomes the last `DIRECTIVE`. The text after it is data and produces no tokens.

## Embedded SQL

`EXEC SQL`, both words on one line, starts an `SQL_BLOCK`. It ends at the first semicolon that is not part of:

| Element | Rule |
|---|---|
| Literal in `'` | A doubled quote stands for the quote itself. [Continues](#continued-text) only after `+` |
| Delimited name in `"` | The same, but it never continues |
| Comment `--` or `//` | Up to the end of the line |
| Comment `/* */` | Can span lines and contain other such comments. It ends when all of them have ended. Quotes, `--` and `//` have no meaning in it |

These are the IBM rules for [continuation](https://www.ibm.com/docs/en/ssw_ibm_i_73/rzajp/rzajpcontinuationirpg.htm) and [comments](https://www.ibm.com/docs/en/ssw_ibm_i_73/rzajp/rzajpcommentsirpg.htm) in embedded SQL. That comments can be nested is stated in the [SQL reference](https://www.ibm.com/docs/en/i/7.5.0?topic=statements-sql-comments). The content of the block, including comments and host variables, is left to the SQL parser.

## Errors

| Code | Position | Recovery |
|---|---|---|
| `UNEXPECTED_CHARACTER` | Group of neighboring characters that cannot start a token | `INVALID` token. It ends before a blank or the next valid token, such as `%trim` in `?%trim(name)` |
| `UNTERMINATED_STRING` | From the start of the literal to the end of the line, in RPGLE code without a semicolon at the very end | In RPGLE code, this text becomes an `INVALID` token. In SQL, the quote is ignored, so the next semicolon ends the block |
| `UNTERMINATED_COMMENT` | `/*` without its own `*/`; one error for each | The characters are ignored, so the next semicolon ends the block |
| `UNTERMINATED_SQL` | The whole block | The block ends at the end of the text, or before a line that starts with `EXEC SQL`, `dcl-*` or `end-*`, a fixed-format line, a directive in a column-limited source, or compile-time data |

Errors are not diagnostics yet: the parser turns them into `SYNTAX_ERROR`, one for each damaged statement. If an `INVALID` literal is not followed by a semicolon on its line, the statement ends there, and the parser continues with the next line.

The lexer handles the thousandth damaged statement like the first. In particular, an SQL comment that has its `*/` is recognized however many comments before it have none, so its text cannot look like calls. How far a single error reaches is limited by the recovery rules above and by the [limitations](#limitations).

The lexer indexes comments when it encounters the first one to avoid rescanning the text for each unterminated comment. With n comment marks, this takes O(n log n) time.

Unbalanced parentheses and missing `end-proc` are not lexical errors. The parser checks them.

## Limitations

- After an operand, an asterisk is read as a multiplication, except in the cases listed above. In rare statements such as `dsply text *ext reply;` this is wrong. It does not affect dependencies.
- `if(a) *rate` is read as an operation extender followed by a special value. With a blank after `if`, it is a multiplication.
- An SQL statement without a semicolon is noticed only at one of the places listed above. Otherwise it extends to the next semicolon, together with the statement in between.
- In a fully free source, a directive does not end such an SQL statement, because a line that starts with `/` can continue a division. In this example, `/copy` becomes part of the first block, which ends before the second `exec sql`:

  ```rpgle
  exec sql select A from T
  /copy copybooks/invoice.rpgleinc
  exec sql commit;
  ```
- If the second part of a continued name is missing, the first word of the next statement is taken for it. The text does not show the difference.
- A damaged literal is not always noticed at its own line. In `x = 'a +` followed by `y = '*';`, the literal ends at the first quote of the second line.
- Names are accepted more generously than by the compiler, because sources converted from national code pages contain other characters in place of `$`, `#` and `@`.
- In column-limited sources, columns are counted in characters. Shift characters of double-byte text, which take up a column on IBM i, are not in the converted file.
