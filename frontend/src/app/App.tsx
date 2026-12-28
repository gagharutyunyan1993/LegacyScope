import { CircleAlert, FolderOpen, RotateCw, X } from 'lucide-react';
import { useCallback, useEffect, useReducer, useRef } from 'react';
import common from '../components/common/common.module.css';
import { count } from '../components/common/kinds';
import { useFileDrop } from '../features/report/useFileDrop';
import { useReport, type LoadFailure } from '../features/report/useReport';
import type { ReportIndex } from '../model/index';
import styles from './App.module.css';
import { INITIAL_STATE, reduce, type ImpactResults } from './state';
import { Workspace } from './Workspace';

export function App() {
  const [state, dispatch] = useReducer(reduce, INITIAL_STATE);
  const open = useCallback((index: ReportIndex, fileName: string, impacts?: ImpactResults) => dispatch({ type: 'open', index, fileName, impacts }), []);
  const { failure, isLoading, openFile, openDemo, dismiss } = useReport(open);
  const isDropping = useFileDrop(openFile);
  const input = useRef<HTMLInputElement>(null);
  const { index, showsImpact } = state;

  useEffect(() => {
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key === 'Escape' && !event.defaultPrevented) {
        dispatch(showsImpact ? { type: 'choose', id: null } : { type: 'select', selection: null });
      }
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, [showsImpact]);

  return (
    <div className={styles.app}>
      <header className={styles.header}>
        <h1 className={styles.brand}>
          <span>LegacyScope</span>
          {index && (
            <>
              <span className={styles.slash}>/</span>
              <span className={styles.project} data-testid="project">
                {state.title}
              </span>
            </>
          )}
        </h1>
        <div className={styles.actions}>
          {isLoading && <span className={styles.muted}>Loading…</span>}
          <input
            ref={input}
            type="file"
            accept=".json,application/json"
            hidden
            data-testid="file"
            onChange={(event) => {
              const file = event.target.files?.[0];
              // Without this, the same file could not be chosen again.
              event.target.value = '';
              if (file) {
                void openFile(file);
              }
            }}
          />
          <button type="button" className={common.button} onClick={() => input.current?.click()}>
            <FolderOpen size={14} /> Open report
          </button>
          <button type="button" className={common.button} onClick={() => void openDemo()}>
            <RotateCw size={14} /> Load demo
          </button>
        </div>
      </header>
      {failure && <Failure failure={failure} hasProject={index !== null} onDismiss={dismiss} />}
      {index ? (
        <Workspace index={index} state={state} dispatch={dispatch} />
      ) : (
        <main className={styles.empty}>{isLoading ? 'Loading the demo project…' : 'Open a report of LegacyScope, or drop it here.'}</main>
      )}
      {isDropping && <div className={styles.drop}>Drop a JSON report to open it</div>}
    </div>
  );
}

function Failure({ failure, hasProject, onDismiss }: { failure: LoadFailure; hasProject: boolean; onDismiss: () => void }) {
  const shown = failure.details.slice(0, 5);
  const more = failure.details.length - shown.length;
  return (
    <div className={styles.failure} role="alert">
      <CircleAlert size={18} color="var(--error)" aria-hidden />
      <div className={styles.failureText}>
        <p>
          <strong>Cannot open {failure.fileName}.</strong> {failure.message}
        </p>
        <ul>
          {shown.map((detail, i) => (
            <li key={i}>{detail}</li>
          ))}
          {more > 0 && <li>{count(more, 'more problem')}</li>}
        </ul>
        {hasProject && <p className={styles.muted}>The current project stays open.</p>}
      </div>
      <button type="button" className={common.icon} aria-label="Dismiss" onClick={onDismiss}>
        <X size={15} />
      </button>
    </div>
  );
}
