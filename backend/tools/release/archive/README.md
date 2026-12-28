# LegacyScope {{version}}

LegacyScope reads the RPGLE sources of a project and writes a JSON report: programs, procedures, database tables, and how they depend on each other. It also shows what a change of a table, a column or a program affects.

It is one executable file. It needs no installation, no IBM i and no network.

## Try it

These commands create a project with one small program and analyze it. Run them in the directory of this file.

Linux and macOS:

```bash
mkdir demo
cat > demo/ORDERSUM.sqlrpgle <<'END'
**FREE
dcl-s total packed(11:2);
exec sql select sum(AMOUNT) into :total from ORDERS where CUSTOMER_ID = 1;
*inlr = *on;
END
./legacyscope --version
./legacyscope analyze demo --output analysis.json
./legacyscope impact demo --target column:ORDERS.CUSTOMER_ID --output impact.json
```

Windows PowerShell:

```powershell
New-Item -ItemType Directory demo | Out-Null
@'
**FREE
dcl-s total packed(11:2);
exec sql select sum(AMOUNT) into :total from ORDERS where CUSTOMER_ID = 1;
*inlr = *on;
'@ | Set-Content demo\ORDERSUM.sqlrpgle -Encoding Ascii
.\legacyscope.exe --version
.\legacyscope.exe analyze demo --output analysis.json
.\legacyscope.exe impact demo --target column:ORDERS.CUSTOMER_ID --output impact.json
```

The list `impact.items` in `impact.json` then contains `program:ORDERSUM`: this program must be checked if the column changes.

## Your own project

Replace `demo` with the directory of your sources. The possible targets are the `id` fields in the report of `analyze`, for example `program:PAYMENT` or `table:ORDERS`.

- `--output` never replaces an existing file, unless you add `--overwrite`. LegacyScope protects source files discovered during analysis. With `--overwrite`, other existing files can be replaced. Choose the output path carefully.
- `--help` shows all options, also after a command: `legacyscope analyze --help`.
- Exit code 0 means the report was generated successfully. Always check diagnostics and `impact.complete` before relying on the result. The exit code is 1 after an error and 2 if the arguments are wrong.

## What is analyzed

Free-form RPGLE that starts with `**FREE`, with embedded SQL, file declarations and copybooks. Files must be UTF-8 text. Fixed-format RPG and COBOL are not supported.

Diagnostics describe detected problems and unsupported constructs. Some dependencies may remain undiscovered. If `complete` in `impact` is `false`, other programs can be affected as well.

## Before the first start

- `checksums.txt`, next to the archive, contains its SHA-256.
- The program is not signed. Windows and macOS can therefore warn you or refuse to start a downloaded copy. Make sure that the archive comes from the official source, and check its SHA-256 before you start the program.

## License

- `LICENSE` is the license of LegacyScope (MIT).
- `LICENSE-Go` is the license of the Go library (BSD-3-Clause). The program contains parts of this library, because it was built with Go.

If you pass the program on, pass on both files with it.
