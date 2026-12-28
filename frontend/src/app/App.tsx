import { CircleAlert, FolderOpen, PanelLeft, PanelRight, RotateCw, TriangleAlert, X } from 'lucide-react';
import { useCallback, useEffect, useReducer, useRef, useState, type Dispatch } from 'react';
import { Diagnostics } from '../components/diagnostics/Diagnostics';
import common from '../components/common/common.module.css';
import { count } from '../components/common/kinds';
import { Explorer } from '../components/explorer/Explorer';
import { Filters } from '../components/explorer/Filters';
import { DependencyGraph } from '../components/graph/DependencyGraph';
import { Inspector } from '../components/inspector/Inspector';
import { useFileDrop } from '../features/report/useFileDrop';
import { useReport, type LoadFailure } from '../features/report/useReport';
import { useDrawing, useGraph } from '../graph/useGraph';
import type { ReportIndex } from '../model/index';
import styles from './App.module.css';
import { INITIAL_STATE, reduce, type Action, type ExplorerState } from './state';

export function App() {
  const [state, dispatch] = useReducer(reduce, INITIAL_STATE);
  const [showsIssues, setShowsIssues] = useState(false);
  const open = useCallback((index: ReportIndex, fileName: string) => {
    dispatch({ type: 'open', index, fileName });
    setShowsIssues(false);
  }, []);
  const { failure, isLoading, openFile, openDemo, dismiss } = useReport(open);
  const isDropping = useFileDrop(openFile);
  const input = useRef<HTMLInputElement>(null);
  const { index } = state;

  useEffect(() => {
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key === 'Escape' && !event.defaultPrevented) {
        dispatch({ type: 'select', selection: null });
      }
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, []);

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
        <Workspace index={index} state={state} dispatch={dispatch} showsIssues={showsIssues} setShowsIssues={setShowsIssues} />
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

interface WorkspaceProps {
  readonly index: ReportIndex;
  readonly state: ExplorerState;
  readonly dispatch: Dispatch<Action>;
  readonly showsIssues: boolean;
  readonly setShowsIssues: (shows: boolean) => void;
}

function Workspace({ index, state, dispatch, showsIssues, setShowsIssues }: WorkspaceProps) {
  const [showsLeft, setShowsLeft] = useState(true);
  const [showsRight, setShowsRight] = useState(true);
  const { reveal, selection } = state;
  const showsEvidence = selection?.kind === 'connection';
  // Whoever looks for a dependency wants to see its evidence.
  useEffect(() => {
    if (reveal && showsEvidence) {
      setShowsRight(true);
    }
    // Not if the selection changes in another way.
  }, [reveal]);
  const graph = useGraph(index, state);
  const { drawing, error } = useDrawing(index, graph);
  const { report } = index;
  const { shown, neighbors } = graph;
  const { mode } = state.view;
  const mayBeIncomplete = report.diagnostics.some(({ mayHideDependencies }) => mayHideDependencies);

  return (
    <>
      <div className={styles.stats}>
        <Stat value={report.programs.length} noun="Program" />
        <Stat value={report.procedures.length} noun="Procedure" />
        <Stat value={report.tables.length} noun="Table" />
        <Stat value={report.dependencies.length} noun="Dependency" />
        <button type="button" className={styles.issues} aria-expanded={showsIssues} onClick={() => setShowsIssues(!showsIssues)}>
          <Stat value={report.diagnostics.length} noun="Issue" />
        </button>
        {mayBeIncomplete && (
          <p className={styles.incomplete} role="status">
            <TriangleAlert size={14} aria-hidden /> Some dependencies may be missing.
            <button type="button" onClick={() => setShowsIssues(true)}>
              Show issues
            </button>
          </p>
        )}
      </div>
      <main className={styles.workspace} data-left={showsLeft} data-right={showsRight}>
        {showsLeft && (
          <aside className={styles.left} aria-label="Explorer">
            <Explorer index={index} selection={state.selection} dispatch={dispatch} onCollapse={() => setShowsLeft(false)} />
            <Filters index={index} view={state.view} dispatch={dispatch} />
          </aside>
        )}
        <section className={styles.center} aria-label="Dependency graph">
          {drawing && (
            <DependencyGraph index={index} state={state} dispatch={dispatch} drawing={drawing} isNeighborhood={neighbors !== null}>
              {!showsLeft && (
                <button type="button" className={common.icon} aria-label="Show explorer" title="Show explorer" onClick={() => setShowsLeft(true)}>
                  <PanelLeft size={16} />
                </button>
              )}
              <div className={styles.modes} role="group" aria-label="Level of detail">
                {(['overview', 'detailed'] as const).map((value) => (
                  <button key={value} type="button" aria-pressed={mode === value} onClick={() => dispatch({ type: 'mode', mode: value })}>
                    {value === 'overview' ? 'Overview' : 'Detailed'}
                  </button>
                ))}
              </div>
              {!showsRight && (
                <button type="button" className={`${common.icon} ${styles.showRight}`} aria-label="Show inspector" title="Show inspector" onClick={() => setShowsRight(true)}>
                  <PanelRight size={16} />
                </button>
              )}
            </DependencyGraph>
          )}
          {neighbors && (
            <div className={styles.neighbors} role="status">
              <span>
                This graph is too large to read. It shows the neighborhood of <strong>{index.byId.get(neighbors.center)?.name ?? 'nothing'}</strong>: {shown.objects.length.toLocaleString('en-US')} of{' '}
                {count(neighbors.total, 'object')}
                {neighbors.omitted > 0 && <>, without {count(neighbors.omitted, 'direct neighbor')}</>}. Choose another object in the explorer.
              </span>
              <span className={styles.modes} role="group" aria-label="Size of the neighborhood">
                {[1, 2].map((steps) => (
                  <button key={steps} type="button" aria-pressed={state.steps === steps} onClick={() => dispatch({ type: 'steps', steps })}>
                    {count(steps, 'step')}
                  </button>
                ))}
              </span>
            </div>
          )}
          {error && <p className={styles.message}>The graph could not be arranged: {error}</p>}
          {drawing && shown.objects.length === 0 && (
            <p className={styles.message}>{index.entities.length === 0 ? 'This project has no programs, tables or copybooks.' : 'The filters hide all objects.'}</p>
          )}
          {showsIssues && <Diagnostics index={index} dispatch={dispatch} onClose={() => setShowsIssues(false)} />}
        </section>
        {showsRight && (
          <aside className={styles.right} aria-label="Inspector">
            <Inspector index={index} state={state} graph={graph} dispatch={dispatch} onCollapse={() => setShowsRight(false)} />
          </aside>
        )}
      </main>
      <footer className={styles.footer}>
        <span data-testid="visible">
          {count(shown.objects.length, 'visible node')} · {count(shown.connections.length, 'connection')}
          {shown.hiddenObjects > 0 && <> · {shown.hiddenObjects.toLocaleString('en-US')} hidden{!neighbors && ' by filters'}</>}
        </span>
        {report.impact && <span>The impact analysis in this report is not shown</span>}
        <span className={styles.local}>Local analysis · LegacyScope {report.analyzerVersion}</span>
      </footer>
    </>
  );
}

function Stat({ value, noun }: { value: number; noun: string }) {
  const [number, ...words] = count(value, noun).split(' ');
  return (
    <span className={styles.stat}>
      <strong>{number}</strong> {words.join(' ')}
    </span>
  );
}
