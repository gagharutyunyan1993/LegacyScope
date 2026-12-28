import { CircleAlert, Info, TriangleAlert, X, type LucideIcon } from 'lucide-react';
import { useState, type Dispatch } from 'react';
import type { Action } from '../../app/state';
import type { ReportIndex } from '../../model/index';
import { SEVERITIES, type Severity } from '../../model/schema';
import common from '../common/common.module.css';
import { LongList } from '../common/LongList';
import { lines } from '../inspector/Inspector';
import styles from './diagnostics.module.css';

const APPEARANCE: Record<Severity, { icon: LucideIcon; color: string; name: string }> = {
  ERROR: { icon: CircleAlert, color: 'var(--error)', name: 'Error' },
  WARNING: { icon: TriangleAlert, color: 'var(--warning)', name: 'Warning' },
  INFO: { icon: Info, color: 'var(--accent)', name: 'Info' },
};

interface Props {
  readonly index: ReportIndex;
  /** Whether the list begins with the issues that can hide dependencies. */
  readonly onlyHiding: boolean;
  readonly dispatch: Dispatch<Action>;
  readonly onClose: () => void;
}

export function Diagnostics({ index, onlyHiding, dispatch, onClose }: Props) {
  const [showsOnlyHiding, setOnlyHiding] = useState(onlyHiding);
  const [hidden, setHidden] = useState<ReadonlySet<Severity>>(new Set());
  const { diagnostics, files } = index.report;
  const shown = diagnostics.filter(({ severity, mayHideDependencies }) => !hidden.has(severity) && (mayHideDependencies || !showsOnlyHiding));
  const hiding = diagnostics.filter(({ mayHideDependencies }) => mayHideDependencies).length;
  const paths = new Map(files.map(({ id, path }) => [id, path]));
  return (
    <section className={styles.panel} aria-label="Issues">
      <div className={styles.head}>
        <h2>Issues</h2>
        {SEVERITIES.map((severity) => {
          const { icon: Icon, color, name } = APPEARANCE[severity];
          return (
            <button
              key={severity}
              type="button"
              className={styles.filter}
              aria-pressed={!hidden.has(severity)}
              onClick={() => {
                const changed = new Set(hidden);
                if (!changed.delete(severity)) {
                  changed.add(severity);
                }
                setHidden(changed);
              }}
            >
              <Icon size={13} color={color} aria-hidden /> {name} {diagnostics.filter((item) => item.severity === severity).length}
            </button>
          );
        })}
        {hiding > 0 && (
          <label className={styles.only}>
            <input type="checkbox" checked={showsOnlyHiding} onChange={() => setOnlyHiding(!showsOnlyHiding)} /> Only those that may hide dependencies ({hiding})
          </label>
        )}
        <button type="button" className={common.icon} aria-label="Close issues" onClick={onClose}>
          <X size={15} />
        </button>
      </div>
      {shown.length === 0 ? (
        <p className={styles.nothing}>{diagnostics.length === 0 ? 'The analyzer found no issues in this project.' : 'The filters hide all issues.'}</p>
      ) : (
        <LongList
          className={styles.list}
          items={shown}
          render={({ id, severity, code, message, mayHideDependencies, fileId, location }) => {
            const { icon: Icon, color, name } = APPEARANCE[severity];
            const owner = index.entities.find((entity) => entity.file?.id === fileId && entity.ownerId === null);
            const path = paths.get(fileId) ?? fileId;
            return (
              <li key={id} data-testid={id}>
                <Icon size={14} color={color} aria-label={name} />
                <div>
                  <p>{message}</p>
                  <p className={styles.place}>
                    <code>{code}</code>
                    {owner ? (
                      <button type="button" title={`Show ${owner.name} in the graph`} onClick={() => dispatch({ type: 'show', id: owner.id })}>
                        {path}
                      </button>
                    ) : (
                      <code>{path}</code>
                    )}
                    {location && <span>{lines(location)}</span>}
                    {mayHideDependencies && <span className={styles.hides}>May hide dependencies</span>}
                  </p>
                </div>
              </li>
            );
          }}
        />
      )}
    </section>
  );
}
