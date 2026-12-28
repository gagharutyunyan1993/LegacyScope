import { PanelLeft, PanelRight, TriangleAlert } from 'lucide-react';
import { useMemo } from 'react';
import common from '../components/common/common.module.css';
import { CategoryIcon, count } from '../components/common/kinds';
import { AffectedList } from '../components/impact/AffectedList';
import { ImpactGraphView } from '../components/impact/ImpactGraphView';
import { ImpactPath } from '../components/impact/ImpactPath';
import { ImpactSummary } from '../components/impact/ImpactSummary';
import impactStyles from '../components/impact/impact.module.css';
import { MissingResult } from '../components/impact/MissingResult';
import { arrangementOf, type ImpactGraph } from '../graph/impact';
import { useDrawing, useImpactGraph } from '../graph/useGraph';
import { entityOf, stepsOf } from '../model/impact';
import type { Entity } from '../model/index';
import type { ImpactResult } from '../model/schema';
import { fullName } from '../model/search';
import styles from './App.module.css';
import { Footer, Modes, Toolbar } from './controls';
import type { WorkspaceProps } from './Workspace';

/** Shows a result of the impact analysis, or how to get it. */
export function ImpactWorkspace(props: WorkspaceProps) {
  const { index, state, dispatch } = props;
  const { impact, impacts } = state;
  const target = impact.target === null ? undefined : entityOf(index, impact.target);
  const result = target && impacts.byTarget.get(target.id);
  return (
    <>
      <ImpactSummary index={index} target={target} result={result} impacts={impacts} dispatch={dispatch} />
      {target && result ? (
        <Result {...props} target={target} result={result} />
      ) : (
        <main className={styles.workspace}>
          <section className={styles.center} aria-label="Impact analysis">
            <Toolbar>
              <Modes state={state} dispatch={dispatch} />
            </Toolbar>
            <MissingResult index={index} target={target} impacts={impacts} dispatch={dispatch} />
          </section>
        </main>
      )}
      {!result && <Footer index={index}>No impact result</Footer>}
    </>
  );
}

function Result({ index, state, dispatch, panels, onPanels, onIssues, issues, target, result }: WorkspaceProps & { target: Entity; result: ImpactResult }) {
  const { impact } = state;
  const { entityId, onlyPath } = impact;
  const chosen = useMemo(() => result.items.find((item) => item.entityId === entityId), [result, entityId]);
  const steps = useMemo(() => (chosen ? stepsOf(index, target.id, chosen) : null), [index, target.id, chosen]);
  const graph = useImpactGraph(index, result, impact);
  const object = entityId === null ? undefined : graph.details.get(entityId);
  // Another target is another subject, so its graph never mixes with this one.
  const { drawing, error } = useDrawing(result, { shown: graph, layoutInput: graph }, arrangementOf(graph));
  const isEmpty = result.items.length === 0;
  const dependencies = graph.connections.reduce((sum, connection) => sum + connection.dependencies.length, 0);

  const controls = (
    <>
      {!panels.left && (
        <button type="button" className={common.icon} aria-label="Show affected entities" title="Show affected entities" onClick={() => onPanels({ ...panels, left: true })}>
          <PanelLeft size={16} />
        </button>
      )}
      <Modes state={state} dispatch={dispatch} />
      {!isEmpty && (
        <div className={styles.modes} role="group" aria-label="Paths">
          <button type="button" aria-pressed={!onlyPath} onClick={() => dispatch({ type: 'onlyPath', onlyPath: false })}>
            All paths
          </button>
          <button type="button" aria-pressed={onlyPath} disabled={!chosen} title={chosen ? undefined : 'Select an affected entity first'} onClick={() => dispatch({ type: 'onlyPath', onlyPath: true })}>
            Selected path
          </button>
        </div>
      )}
      {!panels.right && (
        <button type="button" className={`${common.icon} ${styles.showRight}`} aria-label="Show impact path" title="Show impact path" onClick={() => onPanels({ ...panels, right: true })}>
          <PanelRight size={16} />
        </button>
      )}
    </>
  );
  return (
    <>
      {!result.complete && (
        <p className={impactStyles.warning} role="status">
          <TriangleAlert size={15} aria-hidden />
          <span>
            <strong>Impact analysis may be incomplete.</strong> Some dependencies could not be resolved.
          </span>
          <button type="button" className={common.button} onClick={() => onIssues('hiding')}>
            Show issues
          </button>
        </p>
      )}
      <main className={styles.workspace}>
        {panels.left && (
          <aside className={styles.left} aria-label="Affected entities">
            <AffectedList key={target.id} index={index} result={result} impact={impact} dispatch={dispatch} onCollapse={() => onPanels({ ...panels, left: false })} />
          </aside>
        )}
        <section className={styles.center} aria-label="Impact graph">
          {isEmpty ? (
            <>
              <Toolbar>{controls}</Toolbar>
              <NothingFound target={target} isComplete={result.complete} />
            </>
          ) : drawing ? (
            <ImpactGraphView index={index} result={result} impact={impact} steps={steps} drawing={drawing} dispatch={dispatch}>
              {controls}
            </ImpactGraphView>
          ) : (
            <>
              <Toolbar>{controls}</Toolbar>
              {error === null && (
                <p className={`${styles.message} ${styles.waiting}`} role="status">
                  Arranging the graph…
                </p>
              )}
            </>
          )}
          <Limits graph={graph} />
          {error && <p className={styles.message}>The graph could not be arranged: {error}</p>}
          {issues}
        </section>
        {panels.right && (
          <aside className={styles.right} aria-label="Impact path">
            <ImpactPath index={index} target={target} result={result} chosen={chosen ? entityOf(index, chosen.entityId) : undefined} between={object?.role === 'between' ? object.entity : undefined} step={impact.step} steps={steps} dispatch={dispatch} onCollapse={() => onPanels({ ...panels, right: false })} />
          </aside>
        )}
      </main>
      <Footer index={index}>
        {isEmpty ? 'No affected entities' : `${count(graph.objects.length, 'visible node')} · ${count(dependencies, 'dependency')} · ${count(graph.ownerships.length, 'ownership')}`}
      </Footer>
    </>
  );
}

/** An empty result says what was found, and never that a change is safe. */
function NothingFound({ target, isComplete }: { target: Entity; isComplete: boolean }) {
  return (
    <div className={impactStyles.empty}>
      <CategoryIcon category={target.category} size={30} />
      <h3>No affected entities found</h3>
      <p>No dependencies on {fullName(target)} were found in the analyzed project.</p>
      {!isComplete && <p className={impactStyles.problem}>Some dependencies of this project could not be resolved, so affected entities may be missing here.</p>}
    </div>
  );
}

/** Says what the graph leaves out. The list and the path are always complete. */
function Limits({ graph: { omitted, part, details } }: { graph: ImpactGraph }) {
  if (omitted === 0 && !part) {
    return null;
  }
  const affected = [...details.values()].filter(({ role }) => role === 'affected').length;
  return (
    <div className={styles.neighbors} role="status">
      <span>
        This impact is too large to read.{' '}
        {part && (
          <>
            The graph shows {part.shown.toLocaleString('en-US')} of {count(part.total, 'step')} of the selected path; choose a step on the right to see the others.{' '}
          </>
        )}
        {omitted > 0 && (
          <>
            The graph shows {affected.toLocaleString('en-US')} of {count(affected + omitted, 'affected entity')}, the nearest ones first. Choose another one in the list to see its path.
          </>
        )}
      </span>
    </div>
  );
}
