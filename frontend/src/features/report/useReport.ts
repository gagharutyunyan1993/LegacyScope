import { useCallback, useEffect, useRef, useState } from 'react';
import { record } from '../../app/measure';
import type { ImpactResults } from '../../app/state';
import { readImpactResults } from '../../model/impactResults';
import { buildIndex, type ReportIndex } from '../../model/index';
import { readReport, ReportError } from '../../model/readReport';
import type { Report } from '../../model/schema';

export interface LoadFailure {
  readonly fileName: string;
  readonly message: string;
  readonly details: readonly string[];
}

const DEMO = 'northstar-parts.json';
/** The results for all targets of the demo project, and the one to begin with. */
const DEMO_IMPACT = 'northstar-impact.json';
const DEMO_TARGET = 'column:CUSTOMERS.CREDIT_LIMIT';

/**
 * Loads reports in the browser. A report that cannot be read changes nothing but
 * the message. If a report is chosen while another one loads, the last one wins.
 */
export function useReport(open: (index: ReportIndex, fileName: string, impacts?: ImpactResults) => void) {
  const [failure, setFailure] = useState<LoadFailure | null>(null);
  const [isLoading, setLoading] = useState(false);
  const latest = useRef(0);

  const load = useCallback(
    async (fileName: string, read: () => Promise<ArrayBuffer>, readImpacts?: (report: Report) => Promise<ImpactResults>) => {
      const request = ++latest.current;
      setLoading(true);
      try {
        const bytes = await read();
        if (request !== latest.current) {
          return;
        }
        const start = performance.now();
        const index = buildIndex(readReport(bytes));
        record('load', start);
        const impacts = await readImpacts?.(index.report);
        if (request !== latest.current) {
          return;
        }
        setFailure(null);
        open(index, fileName, impacts);
      } catch (error) {
        if (request === latest.current) {
          setFailure(
            error instanceof ReportError
              ? { fileName, message: error.message, details: error.details }
              : { fileName, message: 'The file could not be read.', details: [error instanceof Error ? error.message : String(error)] },
          );
        }
      } finally {
        if (request === latest.current) {
          setLoading(false);
        }
      }
    },
    [open],
  );

  const openFile = useCallback((file: File) => load(file.name, () => file.arrayBuffer()), [load]);

  const openDemo = useCallback(() => {
    const impacts = fetchDemo(DEMO_IMPACT);
    impacts.catch(() => undefined); // The error is reported when the results are read.
    return load(DEMO, () => fetchDemo(DEMO), (report) => readDemoImpacts(report, impacts));
  }, [load]);

  useEffect(() => void openDemo(), [openDemo]);

  return { failure, isLoading, openFile, openDemo, dismiss: useCallback(() => setFailure(null), []) };
}

async function fetchDemo(file: string): Promise<ArrayBuffer> {
  const response = await fetch(`${import.meta.env.BASE_URL}demo/${file}`);
  if (!response.ok) {
    throw new Error(`The file ${file} of the demo project is not available (${response.status}).`);
  }
  return response.arrayBuffer();
}

/** Without its results, the demo project can still be explored. */
async function readDemoImpacts(report: Report, bytes: Promise<ArrayBuffer>): Promise<ImpactResults> {
  try {
    return { byTarget: readImpactResults(report, await bytes), initialTarget: DEMO_TARGET, problem: null };
  } catch (error) {
    return { byTarget: new Map(), initialTarget: DEMO_TARGET, problem: error instanceof Error ? error.message : String(error) };
  }
}
