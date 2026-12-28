import { ChevronRight, PanelLeftClose, Search, X } from 'lucide-react';
import { useDeferredValue, useMemo, useState, type Dispatch } from 'react';
import type { Action, ImpactState } from '../../app/state';
import { levelOf, LEVELS, type Level } from '../../model/impact';
import type { Entity, ReportIndex } from '../../model/index';
import type { ImpactResult } from '../../model/schema';
import { fold, fullName } from '../../model/search';
import common from '../common/common.module.css';
import { CategoryIcon, count, kindName } from '../common/kinds';
import { LongList } from '../common/LongList';
import explorer from '../explorer/explorer.module.css';
import styles from './impact.module.css';

interface Props {
  readonly index: ReportIndex;
  readonly result: ImpactResult;
  readonly impact: ImpactState;
  readonly dispatch: Dispatch<Action>;
  readonly onCollapse: () => void;
}

interface Affected {
  readonly entity: Entity;
  readonly distance: number;
}

/** All affected entities by distance, however many the graph can show. */
export function AffectedList({ index, result, impact, dispatch, onCollapse }: Props) {
  const [query, setQuery] = useState('');
  const deferred = useDeferredValue(query);
  const affected = useMemo(
    () =>
      result.items.flatMap(({ entityId, distance }): Affected[] => {
        const entity = index.byId.get(entityId);
        return entity ? [{ entity, distance }] : [];
      }),
    [index, result],
  );
  const { hiddenLevels } = impact;
  const matches = useMemo(() => find(affected, deferred), [affected, deferred]);
  const shown = useMemo(() => matches.filter(({ distance }) => !hiddenLevels.has(levelOf(distance))), [matches, hiddenLevels]);
  const groups = useMemo(() => {
    const byDistance = new Map<number, Affected[]>();
    for (const item of shown) {
      const group = byDistance.get(item.distance);
      if (group) {
        group.push(item);
      } else {
        byDistance.set(item.distance, [item]);
      }
    }
    return [...byDistance].sort(([a], [b]) => a - b);
  }, [shown]);
  const kinds = useMemo(() => {
    const numbers = new Map<string, number>();
    affected.forEach(({ entity }) => numbers.set(entity.kind, (numbers.get(entity.kind) ?? 0) + 1));
    return ['program', 'procedure', 'copybook'].flatMap((kind) => (numbers.has(kind) ? [count(numbers.get(kind) ?? 0, kind)] : [])).join(' · ');
  }, [affected]);
  const choose = (id: string) => dispatch({ type: 'choose', id, isRevealed: true });

  return (
    <>
      <h2 className={common.panelTitle}>
        <span>
          Affected entities <span className={styles.total}>{affected.length.toLocaleString('en-US')}</span>
        </span>
        <button type="button" className={common.icon} aria-label="Hide affected entities" title="Hide affected entities" onClick={onCollapse}>
          <PanelLeftClose size={15} />
        </button>
      </h2>
      {affected.length > 0 && (
        <>
          <p className={styles.kinds}>{kinds}</p>
          <div className={explorer.search}>
            <Search size={14} aria-hidden />
            <input
              type="text"
              role="searchbox"
              aria-label="Search affected entities"
              placeholder="Search affected entities"
              autoComplete="off"
              spellCheck={false}
              value={query}
              onChange={(event) => setQuery(event.target.value)}
              onKeyDown={(event) => {
                if (event.key === 'Escape' && query !== '') {
                  event.preventDefault();
                  setQuery('');
                }
                // The list can be one query behind the text while the user types.
                const text = event.currentTarget.value;
                if (event.key === 'Enter' && text.trim() !== '') {
                  const [first] = find(affected, text).filter(({ distance }) => !hiddenLevels.has(levelOf(distance)));
                  if (first) {
                    choose(first.entity.id);
                  }
                }
              }}
            />
            {query !== '' && (
              <button type="button" className={common.icon} aria-label="Clear search" onClick={() => setQuery('')}>
                <X size={13} />
              </button>
            )}
          </div>
          <Levels affected={affected} hidden={hiddenLevels} dispatch={dispatch} />
        </>
      )}
      <nav className={explorer.lists} aria-label="Affected entities">
        {/* A long chain has as many distances as programs. */}
        <LongList items={groups} active={groups.findIndex(([, items]) => items.some(({ entity }) => entity.id === impact.entityId))} render={([distance, items]) => <Group key={distance} distance={distance} items={items} chosen={impact.entityId} onChoose={choose} />} />
        {shown.length === 0 && matches.length === 0 && affected.length > 0 && <p className={explorer.nothing}>Nothing found.</p>}
        {affected.length === 0 && <p className={explorer.nothing}>No affected entities found.</p>}
        {matches.length > shown.length && (
          <p className={explorer.nothing}>The filter hides {count(matches.length - shown.length, 'entity')}.</p>
        )}
      </nav>
    </>
  );
}

/** Finds names and identifiers. Equal names come first. */
function find(affected: readonly Affected[], query: string): readonly Affected[] {
  const wanted = fold(query.trim());
  if (wanted === '') {
    return affected;
  }
  const found = affected.filter(({ entity }) => fold(fullName(entity)).includes(wanted) || fold(entity.id).includes(wanted));
  const isEqual = ({ entity }: Affected) => Number(fold(entity.name) === wanted);
  return found.sort((a, b) => isEqual(b) - isEqual(a));
}

function Levels({ affected, hidden, dispatch }: { affected: readonly Affected[]; hidden: ReadonlySet<Level>; dispatch: Dispatch<Action> }) {
  const deepest = affected.reduce((max, { distance }) => Math.max(max, distance), 0);
  const existing = LEVELS.filter((level) => affected.some(({ distance }) => levelOf(distance) === level));
  if (existing.length < 2) {
    return null;
  }
  return (
    <div className={styles.levels} role="group" aria-label="Distances">
      {existing.map((level) => {
        const name = level === 4 && deepest > 4 ? 'D4+' : `D${level}`;
        return (
          <button key={level} type="button" data-level={level} aria-pressed={!hidden.has(level)} title={`Show or hide the distance ${name.slice(1)}`} onClick={() => dispatch({ type: 'level', level })}>
            {name}
          </button>
        );
      })}
    </div>
  );
}

function Group({ distance, items, chosen, onChoose }: { distance: number; items: readonly Affected[]; chosen: string | null; onChoose: (id: string) => void }) {
  const [isOpen, setOpen] = useState(true);
  return (
    <li>
      <h3>
        <button type="button" className={explorer.group} aria-expanded={isOpen} onClick={() => setOpen(!isOpen)}>
          <ChevronRight size={13} aria-hidden />
          <i className={styles.dot} data-level={levelOf(distance)} />
          {distance === 0 ? 'Owner' : distance === 1 ? 'Direct' : `Distance ${distance}`}
          <span>{items.length.toLocaleString('en-US')}</span>
        </button>
      </h3>
      {isOpen && (
        <LongList
          items={items}
          active={items.findIndex(({ entity }) => entity.id === chosen)}
          render={({ entity }) => (
            <li key={entity.id}>
              <button type="button" className={explorer.row} aria-current={entity.id === chosen || undefined} title={entity.id} onClick={() => onChoose(entity.id)}>
                <CategoryIcon category={entity.category} />
                <span className={explorer.name}>
                  {entity.name} <small>{entity.context ?? kindName(entity)}</small>
                </span>
              </button>
            </li>
          )}
        />
      )}
    </li>
  );
}
