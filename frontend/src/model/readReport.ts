import type * as z from 'zod';
import { findContradictions } from './references';
import { reportSchema, SCHEMA_VERSION, type Report } from './schema';

/** Why a file cannot be shown. The details are for people who create reports. */
export class ReportError extends Error {
  readonly details: readonly string[];

  constructor(message: string, details: readonly string[] = []) {
    super(message);
    this.name = 'ReportError';
    this.details = details;
  }
}

/** Reads a report and checks it completely. Throws a ReportError. */
export function readReport(bytes: ArrayBuffer | Uint8Array): Report {
  const value = parseJson(bytes);
  if (typeof value !== 'object' || value === null || !('schemaVersion' in value)) {
    throw new ReportError('This file is not a LegacyScope report.', ['The field schemaVersion is missing.']);
  }
  if (value.schemaVersion !== SCHEMA_VERSION) {
    const version = typeof value.schemaVersion === 'string' ? value.schemaVersion : 'unknown';
    throw new ReportError(`Reports of the version ${version} are not supported.`, [`The explorer reads version ${SCHEMA_VERSION}.`]);
  }
  const result = reportSchema.safeParse(value);
  if (!result.success) {
    throw new ReportError('The report does not have the expected format.', result.error.issues.map(describe));
  }
  const report: Report = result.data;
  const contradictions = findContradictions(report);
  if (contradictions.length > 0) {
    throw new ReportError('The report contradicts itself.', contradictions);
  }
  return report;
}

/** Reads JSON in UTF-8. Throws a ReportError. */
export function parseJson(bytes: ArrayBuffer | Uint8Array): unknown {
  return parse(decode(bytes));
}

function decode(bytes: ArrayBuffer | Uint8Array): string {
  try {
    return new TextDecoder('utf-8', { fatal: true }).decode(bytes);
  } catch {
    throw new ReportError('The file is not UTF-8 text.', [
      'Windows PowerShell 5.1 converts reports that are redirected with ">". Use the option --output instead.',
    ]);
  }
}

function parse(text: string): unknown {
  try {
    return JSON.parse(text) as unknown;
  } catch (error) {
    throw new ReportError('The file is not valid JSON.', [error instanceof Error ? error.message : String(error)]);
  }
}

/** For example: dependencies[3].type: Invalid option ... */
export function describe(issue: z.core.$ZodIssue): string {
  const path = issue.path.map((key) => (typeof key === 'number' ? `[${key}]` : `.${String(key)}`)).join('');
  return `${path.replace(/^\./, '') || 'report'}: ${issue.message}`;
}
