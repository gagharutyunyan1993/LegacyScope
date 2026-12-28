import { useState, type ReactNode } from 'react';
import { count } from './kinds';
import styles from './common.module.css';

const PAGE = 100;

/** Shows the first items at once and the others on demand. */
export function LongList<T>({ items, className, render }: { items: readonly T[]; className?: string | undefined; render: (item: T) => ReactNode }) {
  const [limit, setLimit] = useState(PAGE);
  const hidden = items.length - limit;
  return (
    <ul className={className}>
      {items.slice(0, limit).map(render)}
      {hidden > 0 && (
        <li>
          <button type="button" className={styles.more} onClick={() => setLimit(limit + 5 * PAGE)}>
            Show more ({count(hidden, 'item')} left)
          </button>
        </li>
      )}
    </ul>
  );
}
