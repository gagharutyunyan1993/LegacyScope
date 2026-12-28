import { Handle, Position, type Node, type NodeProps } from '@xyflow/react';
import { memo } from 'react';
import type { ImpactObject } from '../../graph/impact';
import type { Direction } from '../../graph/layout';
import { levelOf } from '../../model/impact';
import { CategoryIcon, kindName } from '../common/kinds';
import styles from './graph.module.css';

export type ImpactNodeType = Node<{ object: ImpactObject; direction: Direction }, 'impact'>;

export const ImpactNode = memo(function ImpactNode({ data: { object, direction } }: NodeProps<ImpactNodeType>) {
  const { entity, role, distance, isExtra } = object;
  const kind = kindName(entity);
  return (
    <div className={styles.impact} data-role={role} data-level={distance === null ? undefined : levelOf(distance)} data-extra={isExtra} title={`${kind} ${entity.id}`}>
      <Handle type="target" position={direction === 'down' ? Position.Top : Position.Left} className={styles.handle} isConnectable={false} />
      <CategoryIcon category={entity.category} size={17} />
      <div className={styles.nodeText}>
        <div className={styles.nodeName}>{entity.name}</div>
        <div className={styles.nodeDetail}>{[kind, entity.context].filter(Boolean).join(' · ')}</div>
        <div className={styles.reason}>{reasonOf(object)}</div>
      </div>
      {(role === 'target' || distance !== null) && <span className={styles.distance}>{distance === null ? 'Target' : `D${distance}`}</span>}
      <Handle type="source" position={direction === 'down' ? Position.Bottom : Position.Right} className={styles.handle} isConnectable={false} />
    </div>
  );
});

/** Why an object is in the graph. */
export function reasonOf({ entity, role, distance, isExtra }: ImpactObject): string {
  if (role === 'target') {
    return 'Changes';
  }
  if (role === 'between') {
    // Only the use of all columns leads from a column to its table.
    return entity.kind === 'table' ? 'Used with all columns' : 'Part of the target';
  }
  if (isExtra) {
    return 'Hidden, but on the path';
  }
  return distance === 0 ? 'Owner of the target' : distance === 1 ? 'Direct impact' : 'Indirect impact';
}
