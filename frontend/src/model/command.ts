// The command line that calculates a missing result. The arguments are described
// in docs/cli.md.

export const SHELLS = ['bash', 'powershell'] as const;
export type Shell = (typeof SHELLS)[number];

export interface Analysis {
  /** The directory with the sources, as the user writes it. */
  readonly directory: string;
  readonly projectName: string | null;
  readonly target: string;
}

const PROGRAM: Record<Shell, string> = { bash: 'legacyscope', powershell: '.\\legacyscope.exe' };

/**
 * Returns one command. All values are quoted, so no character has a meaning for
 * the shell. The only exception is the home directory at the start of the
 * directory: a name or a target must arrive as it is.
 */
export function impactCommand(shell: Shell, { directory, projectName, target }: Analysis): string {
  const quote = shell === 'bash' ? quoteForBash : quoteForPowerShell;
  const path = pathOf(shell, directory);
  const project = shell === 'bash' ? quoteDirectoryForBash(path) : quote(path);
  const name = !projectName ? [] : projectName.startsWith('-') ? [quote(`--name=${projectName}`)] : ['--name', quote(projectName)];
  return [PROGRAM[shell], 'impact', project, ...name, '--target', quote(target), '--output', 'impact.json'].join(' ');
}

function pathOf(shell: Shell, directory: string): string {
  // Windows PowerShell 5.1 would take "C:\my code\" for an open quotation.
  const path = shell === 'powershell' ? directory.replace(/(?<=[^\\:])\\+$/, '') : directory;
  // A leading dash would be an option.
  return path.startsWith('-') ? `./${path}` : path;
}

/** Between single quotes, only the single quote itself has a meaning. */
function quoteForBash(value: string): string {
  return `'${value.replaceAll("'", `'\\''`)}'`;
}

/** Bash finds the home directory only outside of quotes. */
function quoteDirectoryForBash(path: string): string {
  const home = /^~(?=\/|$)\/?/.exec(path)?.[0] ?? '';
  const rest = path.slice(home.length);
  return home !== '' && rest === '' ? home : home + quoteForBash(rest);
}

/** PowerShell also accepts typographic quotes as single quotes. */
function quoteForPowerShell(value: string): string {
  return `'${value.replace(/['\u2018-\u201B]/g, '$&$&')}'`;
}

/** Before version 7.3, PowerShell passes some arguments to programs in a damaged form. */
export function needsNewPowerShell({ directory, projectName, target }: Analysis): boolean {
  return [pathOf('powershell', directory), projectName ?? '', target].some((value) => value.includes('"') || /\s.*\\$/s.test(value));
}
