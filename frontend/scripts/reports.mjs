// Creates the reports that the explorer and its tests use, with the real
// command line of LegacyScope. Reports are never edited by hand.
//
//   node scripts/reports.mjs demo        the demo report and its impact results in public/demo
//   node scripts/reports.mjs fixtures    the reports in tests/fixtures and impact results in tests/impacts
//   node scripts/reports.mjs check       fails if one of these files is out of date
//   node scripts/reports.mjs large       a project with 1,002 files, in tests/generated
//   node scripts/reports.mjs large-impact   the same with the impact on its table
//
// LEGACYSCOPE_BINARY can name a compiled program. Otherwise Go must be installed.
import { execFileSync } from 'node:child_process';
import { tmpdir } from 'node:os';
import { fileURLToPath } from 'node:url';
import { runCommand } from './reportCommands.mjs';

process.exitCode = runCommand(process.argv[2] ?? '', {
  root: fileURLToPath(new URL('../..', import.meta.url)),
  temporary: tmpdir(),
  env: process.env,
  execute: execFileSync,
  log: console.log,
  logError: console.error,
});
