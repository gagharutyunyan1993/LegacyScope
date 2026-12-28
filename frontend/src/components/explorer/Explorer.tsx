import { ChevronRight, PanelLeftClose, Search, X } from 'lucide-react';
import { useDeferredValue, useMemo, useState, type Dispatch } from 'react';
import type { Action, Selection } from '../../app/state';
import type { Entity, Kind, ReportIndex } from '../../model/index';
import { fullName, search } from '../../model/search';
import common from '../common/common.module.css';
import { CATEGORY_NAMES, CategoryIcon, kindName, TYPE_NAMES } from '../common/kinds';
import { LongList } from '../common/LongList';
import styles from './explorer.module.css';

/** Columns are listed with their table in the inspector, and by the search. */
const GROUPS: readonly Kind[] = ['program', 'procedure', 'table', 'copybook'];

interface Props {
  readonly index: ReportIndex;
  readonly selection: Selection | null;
  readonly query: string;
  readonly onQuery: (query: string) => void;
  readonly dispatch: Dispatch<Action>;
  readonly onCollapse: () => void;
}

export function Explorer({ index, selection, query, onQuery, dispatch, onCollapse }: Props) {
  const deferred = useDeferredValue(query);
  const results = useMemo(() => search(index, deferred), [index, deferred]);
  const selected = selection?.kind === 'entity' ? selection.id : null;
  const show = (id: string) => dispatch({ type: 'show', id });

  return (
    <>
      <h2 className={common.panelTitle}>
        Explorer
        <button type="button" className={common.icon} aria-label="Hide explorer" title="Hide explorer" onClick={onCollapse}>
          <PanelLeftClose size={15} />
        </button>
      </h2>
      <div className={styles.search}>
        <Search size={14} aria-hidden />
        <input
          type="text"
          role="searchbox"
          aria-label="Search by name or identifier"
          placeholder="Search name or dep:4"
          autoComplete="off"
          spellCheck={false}
          value={query}
          onChange={(event) => onQuery(event.target.value)}
          onKeyDown={(event) => {
            if (event.key === 'Escape' && query !== '') {
              event.preventDefault();
              onQuery('');
            }
            // The list can be one query behind the text while the user types.
            const text = event.currentTarget.value;
            const [first] = event.key !== 'Enter' ? [] : text === deferred ? results : search(index, text);
            if (first) {
              dispatch(first.kind === 'entity' ? { type: 'show', id: first.entity.id } : { type: 'showDependency', id: first.dependency.id });
            }
          }}
        />
        {query !== '' && (
          <button type="button" className={common.icon} aria-label="Clear search" onClick={() => onQuery('')}>
            <X size={13} />
          </button>
        )}
      </div>
      <nav className={styles.lists} aria-label="Objects of the project">
        {deferred.trim() !== '' ? (
          results.length > 0 ? (
            <LongList
              key={deferred}
              items={results}
              render={(result) => {
                if (result.kind === 'entity') {
                  const { entity } = result;
                  return <Row key={entity.id} entity={entity} name={fullName(entity)} detail={kindName(entity)} isSelected={entity.id === selected} onClick={() => show(entity.id)} />;
                }
                const { id, source, target, type } = result.dependency;
                const [from, to] = [index.byId.get(source), index.byId.get(target)];
                return (
                  <li key={id}>
                    <button type="button" className={styles.row} onClick={() => dispatch({ type: 'showDependency', id })}>
                      <span className={styles.name}>
                        {id}{' '}
                        <small>
                          {from && fullName(from)} {TYPE_NAMES[type].toLowerCase()} {to && fullName(to)}
                        </small>
                      </span>
                    </button>
                  </li>
                );
              }}
            />
          ) : (
            <p className={styles.nothing}>Nothing found.</p>
          )
        ) : (
          GROUPS.map((kind) => <Group key={kind} kind={kind} entities={index.entities.filter((entity) => entity.kind === kind)} selected={selected} onShow={show} />)
        )}
      </nav>
    </>
  );
}

function Group({ kind, entities, selected, onShow }: { kind: Kind; entities: readonly Entity[]; selected: string | null; onShow: (id: string) => void }) {
  const [isOpen, setOpen] = useState(true);
  return (
    <section>
      <h3>
        <button type="button" className={styles.group} aria-expanded={isOpen} onClick={() => setOpen(!isOpen)}>
          <ChevronRight size={13} aria-hidden />
          {CATEGORY_NAMES[kind]}
          <span>{entities.length.toLocaleString('en-US')}</span>
        </button>
      </h3>
      {isOpen && (
        <LongList
          items={entities}
          render={(entity) => (
            <Row key={entity.id} entity={entity} name={entity.name} detail={entity.category === 'external' ? 'External' : entity.context} isSelected={entity.id === selected} onClick={() => onShow(entity.id)} />
          )}
        />
      )}
    </section>
  );
}

function Row({ entity, name, detail, isSelected, onClick }: { entity: Entity; name: string; detail: string | null; isSelected: boolean; onClick: () => void }) {
  return (
    <li>
      <button type="button" className={styles.row} aria-current={isSelected || undefined} title={entity.id} onClick={onClick}>
        <CategoryIcon category={entity.category} />
        <span className={styles.name}>
          {name} {detail && <small>{detail}</small>}
        </span>
      </button>
    </li>
  );
}
