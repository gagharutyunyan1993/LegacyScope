import ELK from 'elkjs/lib/elk-api';
import workerUrl from 'elkjs/lib/elk-worker.min.js?url';

/** Computes layouts in a worker, so the page stays responsive. */
export const elk = new ELK({ workerFactory: () => new Worker(workerUrl) });
