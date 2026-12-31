# LegacyScope {{version}}

LegacyScope maps dependencies in RPGLE projects. Use `analyze` to list programs, procedures, tables and their relationships in JSON. Use `impact` to see which parts of the project depend on a given object or column.

Run the executable directly. You need no installation, IBM i connection or network access.

## Try it

Run the commands for your system from the directory containing this README. They create a small program that reads `ORDERS` and show how a change to `CUSTOMER_ID` would affect it.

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

Open `impact.json` and look for `program:ORDERSUM` in `impact.items`. This is the program to review if `ORDERS.CUSTOMER_ID` changes.

## Your own project

Replace `demo` with your source directory. Choose a target from the `id` fields in the analysis report, such as `program:PAYMENT` or `table:ORDERS`.

- `--output` creates a new file. Use `--overwrite` only if you intend to replace the destination. LegacyScope protects source files discovered during analysis. Other files at the chosen path can be overwritten.
- Run `legacyscope --help` for general options or `legacyscope analyze --help` for command-specific help.
- Exit code 0 means the report was generated. Check the diagnostics and `impact.complete` before relying on it. Execution errors return 1 and invalid arguments return 2.

## What is analyzed

LegacyScope reads UTF-8 free-form RPGLE beginning with `**FREE`, including embedded SQL, file declarations and copybooks. Fixed-format RPG and COBOL are unsupported.

Diagnostics flag problems and unsupported constructs the analyzer detected. If `impact.complete` is `false`, other programs may also be affected. Even a complete report can miss dependencies.

## Before the first start

- Download `checksums.txt` alongside the archive and verify the archive's SHA-256 checksum.
- Windows and macOS may warn you or block execution because the program has no publisher signature. Verify the source of the download before running it.

## License

- `LICENSE` covers LegacyScope under the Mozilla Public License 2.0. The source for the official release is available at <https://github.com/gagharutyunyan1993/LegacyScope/tree/v{{version}}>.
- `LICENSE-Go` covers the parts of the Go standard library included in the executable (BSD-3-Clause).

Include both license files when redistributing the program. Tell recipients where to obtain the corresponding source code, including any changes you made to files covered by the MPL.
