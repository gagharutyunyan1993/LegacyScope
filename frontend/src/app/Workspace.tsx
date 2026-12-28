import { PanelLeft, PanelRight, TriangleAlert } from 'lucide-react';
import { useEffect, useState, type Dispatch, type ReactNode } from 'react';
import { Diagnostics } from '../components/diagnostics/Diagnostics';
import common from '../components/common/common.module.css';
import { count } from '../components/common/kinds';
import { Explorer } from '../components/explorer/Explorer';
import { Filters } from '../components/explorer/Filters';
import { DependencyGraph } from '../components/graph/DependencyGraph';
import { Inspector } from '../components/inspector/Inspector';
import { useDrawing, useGraph } from '../graph/useGraph';
import type { ReportIndex } from '../model/index';
import styles from './App.module.css';
import { Footer, Modes, Toolbar } from './controls';
import { ImpactWorkspace } from './ImpactWorkspace';
import type { Action, ExplorerState } from './state';

interface Props {
  readonly index: ReportIndex;
  readonly state: ExplorerState;
  readonly dispatch: Dispatch<Action>;
}

/** The panels at the sides of the graph. */
interface Panels {
  readonly left: boolean;
  readonly right: boolean;
}

export interface WorkspaceProps extends Props {
  readonly panels: Panels;
  readonly onPanels: (panels: Panels) => void;
  /** The open list of issues. */
  readonly issues: ReactNode;
  readonly onIssues: (shown: 'all' | 'hiding' | null) => void;
}

/** Shows the dependencies or an impact. What does not belong to one of them stays. */
export function Workspace({ index, state, dispatch }: Props) {
  const [panels, onPanels] = useState<Panels>({ left: true, right: true });
  const [query, setQuery] = useState('');
  // The list of issues belongs to one report.
  const [issuesOf, setIssuesOf] = useState<{ index: ReportIndex; shown: 'all' | 'hiding' } | null>(null);
  const shown = issuesOf?.index === index ? issuesOf.shown : null;
  const onIssues = (next: typeof shown) => setIssuesOf(next && { index, shown: next });
  const issues = shown && <Diagnostics key={shown} index={index} onlyHiding={shown === 'hiding'} dispatch={dispatch} onClose={() => onIssues(null)} />;
  const props = { index, state, dispatch, panels, onPanels, issues, onIssues };
  return state.showsImpact ? <ImpactWorkspace {...props} /> : <DependencyWorkspace {...props} query={query} onQuery={setQuery} />;
}

function DependencyWorkspace({ index, state, dispatch, panels, onPanels, issues, onIssues, query, onQuery }: WorkspaceProps & { query: string; onQuery: (query: string) => void }) {
  const { reveal, selection } = state;
  const showsEvidence = selection?.kind === 'connection';
  // Whoever looks for a dependency wants to see its evidence.
  useEffect(() => {
    if (reveal && showsEvidence) {
      onPanels({ ...panels, right: true });
    }
    // Not if the selection changes in another way.
  }, [reveal]);
  const graph = useGraph(index, state);
  const { drawing, error } = useDrawing(index, graph);
  const { report } = index;
  const { shown, neighbors } = graph;
  const mayBeIncomplete = report.diagnostics.some(({ mayHideDependencies }) => mayHideDependencies);

  const controls = (
    <>
      {!panels.left && (
        <button type="button" className={common.icon} aria-label="Show explorer" title="Show explorer" onClick={() => onPanels({ ...panels, left: true })}>
          <PanelLeft size={16} />
        </button>
      )}
      <Modes state={state} dispatch={dispatch} />
      {!panels.right && (
        <button type="button" className={`${common.icon} ${styles.showRight}`} aria-label="Show inspector" title="Show inspector" onClick={() => onPanels({ ...panels, right: true })}>
          <PanelRight size={16} />
        </button>
      )}
    </>
  );
  return (
    <>
      <div className={styles.stats}>
        <Stat value={report.programs.length} noun="Program" />
        <Stat value={report.procedures.length} noun="Procedure" />
        <Stat value={report.tables.length} noun="Table" />
        <Stat value={report.dependencies.length} noun="Dependency" />
        <button type="button" className={styles.issues} aria-expanded={issues !== null} onClick={() => onIssues(issues ? null : 'all')}>
          <Stat value={report.diagnostics.length} noun="Issue" />
        </button>
        {mayBeIncomplete && (
          <p className={styles.incomplete} role="status">
            <TriangleAlert size={14} aria-hidden /> Some dependencies may be missing.
            <button type="button" onClick={() => onIssues('all')}>
              Show issues
            </button>
          </p>
        )}
      </div>
      <main className={styles.workspace}>
        {panels.left && (
          <aside className={styles.left} aria-label="Explorer">
            <Explorer index={index} selection={state.selection} query={query} onQuery={onQuery} dispatch={dispatch} onCollapse={() => onPanels({ ...panels, left: false })} />
            <Filters index={index} view={state.view} dispatch={dispatch} />
          </aside>
        )}
        <section className={styles.center} aria-label="Dependency graph">
          {drawing ? (
            <DependencyGraph index={index} state={state} dispatch={dispatch} drawing={drawing} isNeighborhood={neighbors !== null}>
              {controls}
            </DependencyGraph>
          ) : (
            <Toolbar>{controls}</Toolbar>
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
          {issues}
        </section>
        {panels.right && (
          <aside className={styles.right} aria-label="Inspector">
            <Inspector index={index} state={state} graph={graph} dispatch={dispatch} onCollapse={() => onPanels({ ...panels, right: false })} />
          </aside>
        )}
      </main>
      <Footer index={index}>
        {count(shown.objects.length, 'visible node')} · {count(shown.connections.length, 'connection')}
        {shown.hiddenObjects > 0 && <> · {shown.hiddenObjects.toLocaleString('en-US')} hidden{!neighbors && ' by filters'}</>}
      </Footer>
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
