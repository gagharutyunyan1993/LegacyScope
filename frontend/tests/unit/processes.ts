// Runs other programs for tests. Their start takes 0.1 seconds, but several
// seconds while other programs use all processors, and some tests need several of
// them one after the other. Only tests that start a process have this limit.
import { spawn } from 'node:child_process';

/** A process that hangs is ended after this time, so the test reports it and not Vitest. */
export const PROCESS_LIMIT = 90_000;
/** For tests and hooks that start processes. */
export const TEST_LIMIT = PROCESS_LIMIT + 30_000;

export interface Result {
  status: number | null;
  signal: string | null;
  stdout: string;
  stderr: string;
}

/** Starts a program and waits for its end. It fails only if the program cannot be started. */
export const run = (file: string, args: string[], options: { cwd: string; env: NodeJS.ProcessEnv }) =>
  new Promise<Result>((resolve, reject) => {
    const child = spawn(file, args, { ...options, stdio: ['ignore', 'pipe', 'pipe'], timeout: PROCESS_LIMIT });
    const result: Result = { status: null, signal: null, stdout: '', stderr: '' };
    child.stdout.setEncoding('utf8').on('data', (text) => (result.stdout += text));
    child.stderr.setEncoding('utf8').on('data', (text) => (result.stderr += text));
    child.on('error', reject).on('close', (status, signal) => resolve({ ...result, status, signal }));
  });
