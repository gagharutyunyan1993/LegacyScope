# Command Line

`legacyscope` analyzes RPGLE source directories and writes a [JSON report](json-report.md). The standalone executable runs locally without installation, IBM i or an internet connection. When writing a report, it protects the source files discovered during analysis. See [Report files](#report-files).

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

Use `analyze` to find entity identifiers in the report's `id` fields. Programs, procedures, tables, columns and copybooks can be targets. Some unnamed columns are also accepted under the [impact analysis rules](impact-analysis.md) and [identifier format](data-model.md#identifiers).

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

Use `--output` in Windows PowerShell 5.1. Redirecting with `>` converts native program output to UTF-16, which produces an invalid report. PowerShell 7.4 and later, `cmd` and Bash preserve the original bytes.

## Arguments

- Options can appear before or after the project. Specify an option value as the next argument or after `=`. Values beginning with `--` require the `=` form.
- `--overwrite` takes no value and requires `--output`. For example, `--overwrite=true` is invalid.
- After `--`, the next argument is the project even if it starts with a dash.
- Unknown options, repeated options, empty values and an empty project are errors.
- All values must be valid UTF-8 and are used exactly as given, including spaces.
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

Report commands write only the JSON report to standard output, with the same bytes as a file written with `--output`.

**Exit code 0 means that the report was generated successfully.** Detected problems and unsupported constructs appear in the report's `diagnostics` rather than on standard error. Check them and `impact.complete` before relying on the result. Some dependencies may remain undiscovered. See [Known limitations](mvp-scope.md#known-limitations).

A write error on standard output, such as a broken pipe, can leave a partial report. Check the `legacyscope` exit code before consuming the output. In Bash, use `set -o pipefail` when piping the report.

### Exit codes

| Exit code | Meaning |
|---|---|
| 0 | The report, the help or the version was written |
| 1 | [Fatal error](analysis-pipeline.md#fatal-errors) or [internal error](#internal-errors): the command was not completed |
| 2 | Invalid command-line arguments; nothing was analyzed |

If a parser fails in one file, the analysis of the other files continues. The report then contains `PARSER_FAILURE`, and the exit code is 0.

## Messages

Warnings and error reasons occupy one line each. Additional advice or details can follow on separate lines. Control characters, line separators, characters for the text direction and invalid bytes are shown as in `\n`, `\x1b` and `\u202e`, so that the name of a file cannot imitate a message or control the terminal. All other characters are kept.

Messages may include localized text from the operating system. Scripts should rely on the exit code and report.

### Warnings

If a file cannot be read or parsed, the report contains a diagnostic. Because the [reason](analysis-pipeline.md#notices) can vary by computer, it is reported separately as a warning.

```text
warning: <path in the project>: <diagnostic code>: <detail>
```

```text
warning: BADCHARS.rpgle: INVALID_ENCODING: not valid UTF-8 text
warning: src/ORDER.rpgle: UNREADABLE_FILE: Access is denied.
warning: src/PAYMENT.rpgle: PARSER_FAILURE: rpgle/parser.go:142
```

The detail and its colon are omitted if the cause is unknown. Backslashes in paths are escaped as `\\` and can occur in filenames only on Unix. Warnings appear during analysis, so a fatal error may follow them.

The command also warns if it creates a report file but cannot remove its [temporary name](json-report.md#creating-without-replacing). In this case, the report is complete and the exit code is 0.

```text
warning: report file "report.json": the report is complete, but its temporary file was not removed: ...
```

This warning is independent of the project analysis. It is absent from the report and does not affect `ImpactResult.complete`. The temporary file can be deleted manually.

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

A LegacyScope defect can stop the program with exit code 1. The message includes details for a bug report.

```text
legacyscope: internal error: unexpected failure
LegacyScope version: 0.2.0-dev
Location: resolver/project.go:42
```

`Location` identifies the line of LegacyScope code that failed, when known. The message omits the stack trace and failure value because they may contain local paths or analyzed source code.

- Standard output can already contain a part of a report, but never the message.
- An existing report file is not damaged. A [temporary file](json-report.md#temporary-files) can stay.

The Go runtime terminates the process directly after a stack overflow, an out-of-memory error, another fatal runtime error or an unhandled panic in another goroutine. It prints a stack trace starting with `fatal error:` or `panic:` and usually exits with code 2. LegacyScope starts no goroutines of its own.

## Report files

`--output` creates a new file. An existing file is replaced only with `--overwrite`, after the complete report has been written. If analysis or writing fails, the existing report remains intact.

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

If the destination appears while the report is being written, the command cannot tell whether the new object is a file, a directory or a source file. It reports the collision without advising overwrite.

```text
legacyscope: report file "analysis.json" already exists.
Check the destination and try again.
```

LegacyScope does not inspect the destination's contents to verify that it is a report. Choose the path carefully with `--overwrite`, because only source files discovered during analysis are protected. Shell redirection with `>` provides no such protection. The shell truncates the file before LegacyScope starts, even if it is a source file. See [Report files](json-report.md#report-files) for the full rules.
