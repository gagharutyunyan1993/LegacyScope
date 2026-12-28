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

/** Returns one command. All values are quoted, so no character has a meaning for the shell. */
export function impactCommand(shell: Shell, { directory, projectName, target }: Analysis): string {
  const quote = shell === 'bash' ? quoteForBash : quoteForPowerShell;
  const project = pathOf(shell, directory);
  const name = !projectName ? [] : projectName.startsWith('-') ? [quote(`--name=${projectName}`)] : ['--name', quote(projectName)];
  return [PROGRAM[shell], 'impact', quote(project), ...name, '--target', quote(target), '--output', 'impact.json'].join(' ');
}

function pathOf(shell: Shell, directory: string): string {
  // Windows PowerShell 5.1 would take "C:\my code\" for an open quotation.
  const path = shell === 'powershell' ? directory.replace(/(?<=[^\\:])\\+$/, '') : directory;
  // A leading dash would be an option.
  return path.startsWith('-') ? `./${path}` : path;
}

/** Between single quotes, only the single quote itself has a meaning. */
function quoteForBash(value: string): string {
  // The home directory is only found outside of quotes.
  const home = /^~(?=\/|$)\/?/.exec(value)?.[0] ?? '';
  const rest = value.slice(home.length);
  return home + (rest === '' && home !== '' ? '' : `'${rest.replaceAll("'", `'\\''`)}'`);
}

/** PowerShell also accepts typographic quotes as single quotes. */
function quoteForPowerShell(value: string): string {
  return `'${value.replace(/['\u2018-\u201B]/g, '$&$&')}'`;
}

/** Before version 7.3, PowerShell passes some arguments to programs in a damaged form. */
export function needsNewPowerShell({ directory, projectName, target }: Analysis): boolean {
  return [pathOf('powershell', directory), projectName ?? '', target].some((value) => value.includes('"') || /\s.*\\$/s.test(value));
}
