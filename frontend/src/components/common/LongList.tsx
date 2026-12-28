import { useState, type ReactNode } from 'react';
import { count } from './kinds';
import styles from './common.module.css';

const PAGE = 100;

interface Props<T> {
  readonly items: readonly T[];
  readonly className?: string | undefined;
  /** The position of an item that must be shown, or -1. */
  readonly active?: number;
  readonly render: (item: T) => ReactNode;
}

/** Shows one page of the items at once, and the items before and after it on demand. */
export function LongList<T>({ items, className, active = -1, render }: Props<T>) {
  const [shown, setShown] = useState({ ...pageOf(active), active });
  // The page changes only if the item moves out of it, for example through a filter.
  if (shown.active !== active) {
    const isInside = active >= shown.from && active < shown.to;
    setShown(isInside ? { ...shown, active } : { ...pageOf(active), active });
  }
  const { from, to } = shown;
  const left = items.length - to;
  return (
    <ul className={className}>
      {from > 0 && (
        <li>
          <button type="button" className={styles.more} onClick={() => setShown({ ...shown, from: Math.max(0, from - 5 * PAGE) })}>
            Show previous ({count(from, 'item')} before)
          </button>
        </li>
      )}
      {items.slice(from, to).map(render)}
      {left > 0 && (
        <li>
          <button type="button" className={styles.more} onClick={() => setShown({ ...shown, to: to + 5 * PAGE })}>
            Show more ({count(left, 'item')} left)
          </button>
        </li>
      )}
    </ul>
  );
}

/** The page with an item, or the first one. */
function pageOf(position: number) {
  const from = Math.floor(Math.max(0, position) / PAGE) * PAGE;
  return { from, to: from + PAGE };
}
