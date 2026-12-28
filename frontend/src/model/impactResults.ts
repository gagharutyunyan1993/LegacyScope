// Results of the impact analysis for many targets of one report. LegacyScope
// calculates them, see scripts/reports.mjs; the explorer only shows them.
import * as z from 'zod';
import { describe, parseJson, ReportError } from './readReport';
import { findContradictions } from './references';
import { impactSchema, type ImpactResult, type Report } from './schema';

const resultsSchema = z.strictObject({
  report: z.strictObject({ file: z.string(), crc32: z.string() }),
  results: z.array(impactSchema),
});

/**
 * Reads results and makes sure that they belong to the report. Throws a
 * ReportError. The checksum finds results that were made of another report by
 * mistake. Two reports can have the same checksum, although this is very unlikely.
 * The results are also checked like those of any report, so a path never leads to
 * the wrong place.
 */
export function readImpactResults(report: Report, bytes: ArrayBuffer | Uint8Array): ReadonlyMap<string, ImpactResult> {
  const parsed = resultsSchema.safeParse(parseJson(bytes));
  if (!parsed.success) {
    throw new ReportError('The impact results do not have the expected format.', parsed.error.issues.map(describe));
  }
  const { report: origin, results } = parsed.data;
  const checksum = checksumOf(report);
  if (origin.crc32 !== checksum) {
    throw new ReportError('The impact results belong to another report.', [`The checksum of the report is ${checksum} and not ${origin.crc32}.`]);
  }
  const byTarget = new Map<string, ImpactResult>();
  for (const result of results) {
    const problems = findContradictions({ ...report, impact: result });
    if (byTarget.has(result.target)) {
      problems.push(`There are two results for ${result.target}.`);
    }
    if (problems.length > 0) {
      throw new ReportError('The impact results contradict the report.', problems);
    }
    byTarget.set(result.target, result);
  }
  return byTarget;
}

/** The checksum of a report without spaces, which do not matter. */
export function checksumOf(report: Report): string {
  return crc32(new TextEncoder().encode(JSON.stringify(report))).toString(16).padStart(8, '0');
}

/**
 * The usual CRC-32. It finds mistakes and is no protection against an attack.
 * The hash functions of the browser are missing on pages without HTTPS.
 */
function crc32(bytes: Uint8Array): number {
  let crc = ~0;
  for (const byte of bytes) {
    crc ^= byte;
    for (let bit = 0; bit < 8; bit++) {
      crc = (crc >>> 1) ^ (crc & 1 ? 0xedb88320 : 0);
    }
  }
  return ~crc >>> 0;
}
