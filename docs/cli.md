# Command Line

`legacyscope` analyzes a directory with RPGLE sources and writes a [JSON report](json-report.md). It is one executable file: it needs no installation, no IBM i and no other programs. It does not use the network. It only writes the report, and it protects the source files that the analysis has found; see [Report files](#report-files).

## Commands

```text
legacyscope analyze <project> [--name <name>] [--output <file> [--overwrite]]
legacyscope impact  <project> --target <entity id> [--name <name>] [--output <file> [--overwrite]]
legacyscope --help
legacyscope --version
```

| Command | Result |
|---|---|
| `analyze` | Report about all files, programs, procedures, variables, tables, columns and dependencies of the project |
| `impact` | The same report, whose `impact` field also says what a change of the target affects |

| Option | Meaning |
|---|---|
| `--target <entity id>` | Entity that changes. Only for `impact`, and required there |
| `--name <name>` | Project name in the report. Without it, the name is `null` |
| `--output <file>` | Write the report to a new file instead of standard output |
| `--overwrite` | Replace the file given with `--output` if it exists |
| `-h`, `--help` | Show the general help, or after a command its own help |
| `-v`, `--version` | Show the version |

The [identifiers](data-model.md#identifiers) of possible targets are the `id` fields of a report created with `analyze`. Programs, procedures, tables, columns and copybooks can be targets; the [exact rules](impact-analysis.md) also allow some columns that the code does not name.

## Examples

Bash:

```bash
# Report on standard output, for another program
legacyscope analyze ./project | jq '.dependencies | length'

# Report in a new file, then replaced by a later one
legacyscope analyze ./project --name ERP --output analysis.json
legacyscope analyze ./project --name ERP --output analysis.json --overwrite

# What does a change of this column affect?
legacyscope impact ./project --target column:CUSTOMERS.CUSTOMER_ID --output impact.json

# In a script: keep warnings and errors
if ! legacyscope analyze ./project --output analysis.json 2> messages.txt; then
  cat messages.txt
  exit 1
fi
```

PowerShell:

```powershell
.\legacyscope.exe analyze .\project --name ERP --output analysis.json --overwrite
if ($LASTEXITCODE -ne 0) { throw "The analysis failed." }

$report = Get-Content analysis.json -Raw -Encoding UTF8 | ConvertFrom-Json
$report.dependencies.Count
```

Use `--output` in Windows PowerShell 5.1. Its operator `>` converts the output of every program to UTF-16, and the file is then no valid report. PowerShell 7.4 and later, `cmd` and Bash keep the bytes.

## Arguments

- Options can be given before or after the project. A value follows its option as the next argument or after `=`. A value that starts with `--` needs the form with `=`.
- `--overwrite` has no value, so `--overwrite=true` is an error. Without `--output` it is an error, too, because nothing could be replaced.
- After `--`, the next argument is the project even if it starts with a dash.
- Unknown options, repeated options, empty values and an empty project are errors.
- All values must be valid UTF-8. They are used exactly as given; spaces are not trimmed.
- `legacyscope` without arguments shows the general help.
- At the top level, `--help` and `--version` stand alone: any further argument is an error.
- With `--help` after a command, the project and `--target` are not required, but all arguments that are given must be valid. Repeating `--help` is an error, also in its short form.

Help, the version and invalid arguments never start an analysis or create a file.

## Output

| Situation | Standard output | Standard error | Exit code |
|---|---|---|---|
| Report without `--output` | The report | Empty, or [warnings](#warnings) | 0 |
| Report with `--output` | Empty | Empty, or [warnings](#warnings) | 0 |
| Help, version | The text | Empty | 0 |
| [Fatal error](#errors) | Empty | Warnings, then the error | 1 |
| [Internal error](#internal-errors) | Usually empty | Warnings, then the error | 1 |
| Standard output cannot be written | Possibly the beginning of the text | The error | 1 |
| Invalid arguments | Empty | The error | 2 |

Standard output contains nothing but the report: no progress, no message of success, no colors. Its bytes are the same as in a file written with `--output`.

**Exit code 0 does not mean that the project has no problems.** It means that the report was generated successfully. Detected problems and unsupported constructs are `diagnostics` of the report, and they do not appear on standard error. Always check them and `impact.complete` before you rely on the result; some dependencies can remain undiscovered, see [Known limitations](mvp-scope.md#known-limitations).

If standard output cannot be written, for example because its reader has ended, the reader can already have received a part of the report. Check the exit code of `legacyscope` before you use the output; in Bash, `set -o pipefail` does this for a pipe.

### Exit codes

| Exit code | Meaning |
|---|---|
| 0 | The report, the help or the version was written |
| 1 | [Fatal error](analysis-pipeline.md#fatal-errors) or [internal error](#internal-errors): the command was not completed |
| 2 | Invalid command-line arguments; nothing was analyzed |

If a parser fails in one file, the analysis of the other files continues. The report then contains `PARSER_FAILURE`, and the exit code is 0.

## Messages

Every warning and every reason of an error is one line; advice or details can follow in lines of their own. Control characters, line separators, characters for the text direction and invalid bytes are shown as in `\n`, `\x1b` and `\u202e`, so that the name of a file cannot imitate a message or control the terminal. All other characters are kept.

Messages can contain text of the operating system, in its language. Programs should use the exit code and the report instead.

### Warnings

If a file could not be read or parsed, the report contains a diagnostic. The [reason](analysis-pipeline.md#notices) can be different on every computer, so it is only shown as a warning:

```text
warning: <path in the project>: <diagnostic code>: <detail>
```

```text
warning: BADCHARS.rpgle: INVALID_ENCODING: not valid UTF-8 text
warning: src/ORDER.rpgle: UNREADABLE_FILE: Access is denied.
warning: src/PAYMENT.rpgle: PARSER_FAILURE: rpgle/parser.go:142
```

The detail and its colon are missing if nothing is known. In the path, a backslash is written as `\\`; it can only occur in names on Unix. Warnings appear during the analysis, so a fatal error can follow them.

There is one more warning. If the report file was created but its [temporary name](json-report.md#creating-without-replacing) could not be removed, the report is complete and the exit code is 0:

```text
warning: report file "report.json": the report is complete, but its temporary file was not removed: ...
```

This is no diagnostic of the project, so it does not appear in the report and has no influence on `ImpactResult.complete`. The temporary file can be deleted by hand.

### Errors

Fatal errors start with `legacyscope:` and contain the step that failed:

```text
legacyscope: cannot read the project: cannot open the project directory: open ./missing: no such file or directory
legacyscope: cannot analyze the impact: the target "program:NOPE" does not exist, and it is not a column of a table
legacyscope: report file "src/ORDER.rpgle": it is an analyzed source file ("ORDER.rpgle")
```

Errors in the arguments name the command and its help:

```text
legacyscope analyze: missing argument <project>
Run 'legacyscope analyze --help' for usage.
```

### Internal errors

A defect of LegacyScope can stop the whole program. The exit code is 1, and the message contains what is needed to report the defect:

```text
legacyscope: internal error: unexpected failure
LegacyScope version: 0.1.0-dev
Location: resolver/project.go:42
```

`Location` is the line of LegacyScope that failed. It is missing if it is not known. The message contains no stack trace and not the value of the failure, because these can contain local paths and parts of the analyzed sources.

- Standard output can already contain a part of a report, but never the message.
- An existing report file is not damaged. A [temporary file](json-report.md#temporary-files) can stay.

Go does not allow a program to catch every failure. After a stack overflow, a lack of memory, another fatal error of the Go runtime or a failure in another goroutine, the runtime itself ends the process. It prints a stack trace that starts with `fatal error:` or `panic:`, and the exit code is usually 2. LegacyScope starts no goroutines of its own.

## Report files

`--output` creates a new file. An existing file is only replaced with `--overwrite`, and only after the new report is complete, so a failed run never damages it:

| Destination | `--output` | `--output` with `--overwrite` |
|---|---|---|
| New file | Created | Created |
| Earlier report, also a damaged one | Error | Replaced |
| Any other file, such as `README.md`, `script.go` or the hidden file `.old.rpgle` | Error | Replaced |
| Analyzed file, also through a hard link | Error | Error |
| Link, read-only file or directory | Error | Error |
| File in a directory that does not exist | Error | Error |

If only `--overwrite` is missing, the error says so. All other rules have then been checked:

```text
legacyscope: report file "analysis.json" already exists.
Use --overwrite to replace it.
```

Something can also take the name while the report is written, directly before the report gets it. It is then not known whether it is a file, a directory or a source file, so the error gives other advice:

```text
legacyscope: report file "analysis.json" already exists.
Check the destination and try again.
```

LegacyScope does not look into an existing file to find out whether it is a report. Only files that the analysis has found are protected, so choose the output path carefully when you use `--overwrite`. Redirecting with `>` has no such protection: the shell empties the file before LegacyScope starts, even if it is a source file. All rules are in [Report files](json-report.md#report-files).
