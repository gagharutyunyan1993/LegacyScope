// Parts of the page that the dependencies and the impact analysis have in common.
import type { Dispatch, ReactNode } from 'react';
import graph from '../components/graph/graph.module.css';
import type { ReportIndex } from '../model/index';
import styles from './App.module.css';
import type { Action, ExplorerState } from './state';

const NAMES = { overview: 'Overview', detailed: 'Detailed' } as const;

/** Chooses between the two views of the dependencies and the impact analysis. */
export function Modes({ state, dispatch }: { state: ExplorerState; dispatch: Dispatch<Action> }) {
  const { showsImpact, view } = state;
  return (
    <div className={styles.modes} role="group" aria-label="View">
      {(['overview', 'detailed'] as const).map((mode) => (
        <button key={mode} type="button" aria-pressed={!showsImpact && view.mode === mode} onClick={() => dispatch({ type: 'mode', mode })}>
          {NAMES[mode]}
        </button>
      ))}
      <button type="button" aria-pressed={showsImpact} onClick={() => dispatch({ type: 'showImpact' })}>
        Impact
      </button>
    </div>
  );
}

/** The bar above the graph while there is no graph. */
export function Toolbar({ children }: { children: ReactNode }) {
  return (
    <div className={graph.toolbar} role="toolbar" aria-label="Graph">
      {children}
    </div>
  );
}

/** What the page shows instead of a graph: that it is not ready yet, or why there is none. */
export function MissingGraph({ error }: { error: string | null }) {
  return error === null ? (
    <p className={`${styles.message} ${styles.waiting}`} role="status">
      Arranging the graph…
    </p>
  ) : (
    <p className={styles.message}>The graph could not be arranged: {error}</p>
  );
}

/** Says how much the graph shows. */
export function Footer({ index, children }: { index: ReportIndex; children: ReactNode }) {
  return (
    <footer className={styles.footer}>
      <span data-testid="visible">{children}</span>
      <span className={styles.local}>Local analysis · LegacyScope {index.report.analyzerVersion}</span>
    </footer>
  );
}
