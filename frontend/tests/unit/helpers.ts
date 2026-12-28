import { readFileSync } from 'node:fs';
import { buildIndex, type ReportIndex } from '../../src/model/index';
import { readReport } from '../../src/model/readReport';
import type { Report } from '../../src/model/schema';

const root = new URL('../../', import.meta.url);

export const DEMO = 'public/demo/northstar-parts.json';
export const DEMO_IMPACT = 'public/demo/northstar-impact.json';
export const fixture = (name: string) => `tests/fixtures/${name}.json`;

export const bytesOf = (path: string): Uint8Array => readFileSync(new URL(path, root));

export const load = (path: string): ReportIndex => buildIndex(readReport(bytesOf(path)));

/** A report that tests may change before they read it. */
export type Draft = any;

export const draftOf = (path: string): Draft => JSON.parse(new TextDecoder().decode(bytesOf(path))) as Draft;

export const read = (value: unknown): Report => readReport(new TextEncoder().encode(JSON.stringify(value)));
