import { ChevronRight } from 'lucide-react';
import { useMemo, useState, type Dispatch } from 'react';
import type { Action } from '../../app/state';
import { CATEGORIES, type View } from '../../graph/projection';
import type { Category, ReportIndex } from '../../model/index';
import { DEPENDENCY_TYPES } from '../../model/schema';
import { CATEGORY_NAMES, CategoryIcon, TYPE_NAMES } from '../common/kinds';
import styles from './explorer.module.css';

/** In the overview, procedures and columns are a part of other objects. */
const DETAILED_ONLY: ReadonlySet<Category> = new Set(['procedure', 'column']);

export function Filters({ index, view, dispatch }: { index: ReportIndex; view: View; dispatch: Dispatch<Action> }) {
  const [isOpen, setOpen] = useState(true);
  const counts = useMemo(() => {
    const types = new Map(DEPENDENCY_TYPES.map((type) => [type, 0]));
    index.report.dependencies.forEach(({ type }) => types.set(type, (types.get(type) ?? 0) + 1));
    return types;
  }, [index]);
  return (
    <section className={styles.filters} aria-label="Filters">
      <h3>
        <button type="button" className={styles.group} aria-expanded={isOpen} onClick={() => setOpen(!isOpen)}>
          <ChevronRight size={13} aria-hidden />
          Filters
        </button>
      </h3>
      {isOpen && (
        <>
          <fieldset>
            <legend>Objects</legend>
            {CATEGORIES.map((category) => {
              const isUnavailable = view.mode === 'overview' && DETAILED_ONLY.has(category);
              return (
                <label key={category} title={isUnavailable ? 'Available in the detailed view' : undefined} data-disabled={isUnavailable}>
                  <input
                    type="checkbox"
                    checked={view.categories.has(category) && !isUnavailable}
                    disabled={isUnavailable}
                    onChange={() => dispatch({ type: 'category', category })}
                  />
                  <CategoryIcon category={category} size={13} />
                  {CATEGORY_NAMES[category]}
                </label>
              );
            })}
          </fieldset>
          <fieldset>
            <legend>Dependencies</legend>
            {DEPENDENCY_TYPES.map((type) => (
              <label key={type}>
                <input type="checkbox" checked={view.types.has(type)} onChange={() => dispatch({ type: 'dependencyType', dependencyType: type })} />
                {TYPE_NAMES[type]}
                <small>{(counts.get(type) ?? 0).toLocaleString('en-US')}</small>
              </label>
            ))}
          </fieldset>
        </>
      )}
    </section>
  );
}
