# LegacyScope {{version}}

LegacyScope reads the RPGLE sources of a project and writes a JSON report: programs, procedures, database tables, and how they depend on each other. It also shows what a change of a table, a column or a program affects.

It is one executable file. It needs no installation, no IBM i and no network, and it never changes a source file.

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

- `--output` never replaces an existing file, unless you add `--overwrite`. Source files are never replaced.
- `--help` shows all options, also after a command: `legacyscope analyze --help`.
- The exit code is 0 if the report is complete, 1 after an error and 2 if the arguments are wrong.

## What is analyzed

Free-form RPGLE that starts with `**FREE`, with embedded SQL, file declarations and copybooks. Files must be UTF-8 text. Fixed-format RPG and COBOL are not supported.

Read the `diagnostics` of the report: they name every place that could not be analyzed. If `complete` in `impact` is `false`, other programs can be affected as well.

## Before the first start

- `checksums.txt`, next to the archive, contains its SHA-256.
- The program is not signed. Windows and macOS can therefore warn you or refuse to start a downloaded copy. On macOS, `xattr -d com.apple.quarantine legacyscope` removes this mark. Check the SHA-256 first.

## License

MIT, see the file `LICENSE`.
