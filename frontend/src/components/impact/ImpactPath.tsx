import { Crosshair, PanelRightClose, X } from 'lucide-react';
import { useEffect, useRef, type Dispatch } from 'react';
import type { Action } from '../../app/state';
import { explain, LEVELS, type Step } from '../../model/impact';
import type { Entity, ReportIndex } from '../../model/index';
import type { ImpactResult, Location } from '../../model/schema';
import { fullName } from '../../model/search';
import common from '../common/common.module.css';
import { CategoryIcon, count, kindName } from '../common/kinds';
import { LongList } from '../common/LongList';
import inspector from '../inspector/inspector.module.css';
import { AnalyzeButton } from './AnalyzeButton';
import styles from './impact.module.css';

interface Props {
  readonly index: ReportIndex;
  readonly target: Entity;
  readonly result: ImpactResult;
  /** The affected entity to explain. */
  readonly chosen: Entity | undefined;
  /** Or an object of the graph that a path leads through. */
  readonly between: Entity | undefined;
  readonly step: number | null;
  /** The steps to the chosen entity; null if nothing affected is chosen. */
  readonly steps: readonly Step[] | null;
  readonly dispatch: Dispatch<Action>;
  readonly onCollapse: () => void;
}

/** Explains with the evidence of the report why an entity is affected. */
export function ImpactPath({ index, target, result, chosen, between, step, steps, dispatch, onCollapse }: Props) {
  return (
    <>
      <h2 className={common.panelTitle}>
        Impact path
        <button type="button" className={common.icon} aria-label="Hide impact path" title="Hide impact path" onClick={onCollapse}>
          <PanelRightClose size={15} />
        </button>
      </h2>
      <div className={inspector.content}>
        {chosen && steps ? (
          <Path key={chosen.id} index={index} target={target} entity={chosen} steps={steps} active={step} dispatch={dispatch} />
        ) : between ? (
          <Between target={target} entity={between} />
        ) : (
          result.items.length > 0 && <Guide />
        )}
      </div>
    </>
  );
}

function Path({ index, target, entity, steps, active, dispatch }: { index: ReportIndex; target: Entity; entity: Entity; steps: readonly Step[]; active: number | null; dispatch: Dispatch<Action> }) {
  const ids = steps.flatMap((step) => (step.kind === 'dependency' ? [step.dependency.id] : []));
  return (
    <>
      <div className={styles.question}>
        <h3>Why is {entity.name} affected?</h3>
        <button type="button" className={common.icon} aria-label="Clear selection" title="Clear selection" onClick={() => dispatch({ type: 'choose', id: null })}>
          <X size={15} />
        </button>
      </div>
      <p className={styles.length}>
        {ids.length === 0 ? `It owns the target, so it has the distance 0.` : count(ids.length, 'dependency step')}
        {/* The sequence helps only as long as it is short. */}
        {ids.length > 1 && ids.length <= 8 && <code>{ids.join(' → ')}</code>}
      </p>
      <p className={styles.start}>
        <CategoryIcon category={target.category} size={14} />
        <code>{fullName(target)}</code> changes
      </p>
      <LongList
        className={styles.steps}
        items={steps.map((step, position) => ({ step, position }))}
        active={active ?? -1}
        render={({ step, position }) => <PathStep key={position} index={index} step={step} isActive={position === active} onSelect={() => dispatch({ type: 'step', step: position, id: step.to })} />}
      />
      <div className={styles.actions}>
        <AnalyzeButton id={entity.id} dispatch={dispatch} />
        <button type="button" className={common.button} onClick={() => dispatch({ type: 'show', id: entity.id })}>
          <Crosshair size={13} /> Show in graph
        </button>
      </div>
    </>
  );
}

function PathStep({ index, step, isActive, onSelect }: { index: ReportIndex; step: Step; isActive: boolean; onSelect: () => void }) {
  const item = useRef<HTMLLIElement>(null);
  useEffect(() => {
    if (isActive) {
      item.current?.scrollIntoView({ block: 'nearest' });
    }
  }, [isActive]);
  if (step.kind === 'ownership') {
    return (
      <li ref={item} className={styles.step} data-kind="ownership">
        <button type="button" aria-pressed={isActive} onClick={onSelect}>
          <span className={styles.number} aria-hidden>
            –
          </span>
          <span className={styles.reason}>
            <strong>{explain(index, step)}</strong>
            <small>Ownership</small>
          </span>
        </button>
      </li>
    );
  }
  const { id, resolution, allColumns, evidence } = step.dependency;
  return (
    <li ref={item} className={styles.step} data-kind="dependency" data-testid={id}>
      <button type="button" aria-pressed={isActive} onClick={onSelect}>
        <span className={styles.number}>{step.number}</span>
        <span className={styles.reason}>
          <strong>{explain(index, step)}</strong>
          <code className={styles.place}>{placeOf(evidence)}</code>
          <span className={styles.tags}>
            <code>{id}</code>
            <span className={resolution === 'EXACT' ? common.badge : common.ambiguous}>{resolution}</span>
            {allColumns && <span className={common.badge}>All columns</span>}
          </span>
        </span>
      </button>
    </li>
  );
}

/** For example CREDITCHK.sqlrpgle:45–49. */
function placeOf({ file, startLine, endLine }: Location): string {
  return `${file}:${startLine === endLine ? startLine : `${startLine}–${endLine}`}`;
}

/** An object that a path leads through, although it is not affected itself. */
function Between({ target, entity }: { target: Entity; entity: Entity }) {
  return (
    <>
      <div className={inspector.head}>
        <CategoryIcon category={entity.category} size={20} />
        <div>
          <h3>{entity.name}</h3>
          <p>{kindName(entity)}</p>
        </div>
      </div>
      <p className={inspector.note}>
        {entity.id === target.ownerId
          ? `Some code uses all columns of ${entity.name}, so a change of ${target.name} can affect it.`
          : `This ${entity.kind} is a part of the target ${fullName(target)} and changes with it.`}
      </p>
    </>
  );
}

const MEANINGS = ['Owner of the target', 'Direct impact', 'Distance 2', 'Distance 3', 'Distance 4 or more'];

function Guide() {
  return (
    <div className={inspector.legend}>
      <p>Select an affected entity to see why it is affected, with the lines of code that prove it.</p>
      <ul>
        <li>
          <i className={styles.sample} data-level="target" />
          What changes
        </li>
        {LEVELS.map((level) => (
          <li key={level}>
            <i className={styles.sample} data-level={level} />
            {MEANINGS[level]}
          </li>
        ))}
        <Line name="The change can affect the object at the arrow" color="var(--text-secondary)" />
        <Line name="Several targets are possible (ambiguous)" color="var(--warning)" dash="6 4" />
        <Line name="Ownership, which has no distance" color="var(--text-secondary)" dash="2 6" hasArrow={false} />
      </ul>
    </div>
  );
}

function Line({ name, color, dash, hasArrow = true }: { name: string; color: string; dash?: string; hasArrow?: boolean }) {
  return (
    <li>
      <svg width="38" height="12" aria-hidden stroke={color} strokeWidth="1.75" strokeLinecap="round" fill="none">
        <path d="M2 6H34" strokeDasharray={dash} />
        {hasArrow && <path d="M30 2L35 6L30 10" />}
      </svg>
      {name}
    </li>
  );
}
