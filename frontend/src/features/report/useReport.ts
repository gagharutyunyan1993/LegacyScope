import { useCallback, useEffect, useRef, useState } from 'react';
import { record } from '../../app/measure';
import { buildIndex, type ReportIndex } from '../../model/index';
import { readReport, ReportError } from '../../model/readReport';

export interface LoadFailure {
  readonly fileName: string;
  readonly message: string;
  readonly details: readonly string[];
}

const DEMO = 'northstar-parts.json';

/**
 * Loads reports in the browser. A report that cannot be read changes nothing but
 * the message. If a report is chosen while another one loads, the last one wins.
 */
export function useReport(open: (index: ReportIndex, fileName: string) => void) {
  const [failure, setFailure] = useState<LoadFailure | null>(null);
  const [isLoading, setLoading] = useState(false);
  const latest = useRef(0);

  const load = useCallback(
    async (fileName: string, read: () => Promise<ArrayBuffer>) => {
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
        setFailure(null);
        open(index, fileName);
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

  const openDemo = useCallback(
    () =>
      load(DEMO, async () => {
        const response = await fetch(`${import.meta.env.BASE_URL}demo/${DEMO}`);
        if (!response.ok) {
          throw new Error(`The demo report is not available (${response.status}).`);
        }
        return response.arrayBuffer();
      }),
    [load],
  );

  useEffect(() => void openDemo(), [openDemo]);

  return { failure, isLoading, openFile, openDemo, dismiss: useCallback(() => setFailure(null), []) };
}
