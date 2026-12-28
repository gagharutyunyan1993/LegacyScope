import { CircleCheck, TriangleAlert } from 'lucide-react';
import { useMemo, type Dispatch } from 'react';
import type { Action, ImpactResults } from '../../app/state';
import { entityOf, summarize } from '../../model/impact';
import { compare, type Entity, type Kind, type ReportIndex } from '../../model/index';
import type { ImpactResult } from '../../model/schema';
import { fullName } from '../../model/search';
import { CATEGORY_NAMES, CategoryIcon, kindName } from '../common/kinds';
import styles from './impact.module.css';

const KINDS: readonly Kind[] = ['program', 'procedure', 'table', 'column', 'copybook'];

interface Props {
  readonly index: ReportIndex;
  readonly target: Entity | undefined;
  readonly result: ImpactResult | undefined;
  readonly impacts: ImpactResults;
  readonly dispatch: Dispatch<Action>;
}

/** What changes, and the numbers of the result. No filter has an influence on them. */
export function ImpactSummary({ index, target, result, impacts, dispatch }: Props) {
  const numbers = useMemo(() => result && summarize(result), [result]);
  return (
    <section className={styles.summary} aria-label="Impact analysis">
      <div className={styles.target}>
        <p className={styles.kicker}>Impact analysis</p>
        {target ? (
          <h2>
            <CategoryIcon category={target.category} size={16} />
            <span title={target.id}>{fullName(target)}</span>
            <small>{kindName(target)}</small>
            {result && <Completeness isComplete={result.complete} />}
          </h2>
        ) : (
          <h2>No target</h2>
        )}
      </div>
      {numbers && (
        <dl className={styles.numbers}>
          <Metric name={numbers.affected === 1 ? 'Affected entity' : 'Affected entities'} value={numbers.affected} />
          {numbers.owners > 0 && <Metric name="Owner" value={numbers.owners} />}
          <Metric name="Direct" value={numbers.direct} />
          <Metric name="Indirect" value={numbers.indirect} />
          <Metric name="Max depth" value={numbers.depth} />
        </dl>
      )}
      <Targets index={index} current={target} impacts={impacts} dispatch={dispatch} />
    </section>
  );
}

function Completeness({ isComplete }: { isComplete: boolean }) {
  return isComplete ? (
    <span className={styles.complete} title="No issue of the project can hide dependencies">
      <CircleCheck size={13} aria-hidden /> Complete
    </span>
  ) : (
    <span className={styles.incomplete} title="Issues of the project can hide dependencies">
      <TriangleAlert size={13} aria-hidden /> Incomplete
    </span>
  );
}

function Metric({ name, value }: { name: string; value: number }) {
  return (
    <div>
      <dt>{name}</dt>
      <dd>{value.toLocaleString('en-US')}</dd>
    </div>
  );
}

/** Lets the user choose among the results that exist. */
function Targets({ index, current, impacts, dispatch }: Omit<Props, 'target' | 'result'> & { current: Entity | undefined }) {
  const groups = useMemo(() => {
    const entities = [...impacts.byTarget.keys()].flatMap((id) => entityOf(index, id) ?? []);
    return KINDS.flatMap((kind) => {
      const members = entities.filter((entity) => entity.kind === kind).sort((a, b) => compare(fullName(a), fullName(b)));
      return members.length > 0 ? [{ kind, members }] : [];
    });
  }, [index, impacts]);
  const hasResult = current !== undefined && impacts.byTarget.has(current.id);
  if (impacts.byTarget.size === 0 || (impacts.byTarget.size === 1 && hasResult)) {
    return null;
  }
  return (
    <label className={styles.targets}>
      Change of
      <select value={hasResult ? current.id : ''} onChange={(event) => dispatch({ type: 'analyzeImpact', target: event.target.value })}>
        {!hasResult && (
          <option value="" disabled>
            Choose a target
          </option>
        )}
        {groups.map(({ kind, members }) => (
          <optgroup key={kind} label={CATEGORY_NAMES[kind]}>
            {members.map((entity) => (
              <option key={entity.id} value={entity.id}>
                {fullName(entity)}
              </option>
            ))}
          </optgroup>
        ))}
      </select>
    </label>
  );
}
