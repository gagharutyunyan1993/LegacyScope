import { Handle, Position, type Node, type NodeProps } from '@xyflow/react';
import { memo } from 'react';
import type { Entity } from '../../model/index';
import { CategoryIcon, kindName } from '../common/kinds';
import styles from './graph.module.css';

export type EntityNodeType = Node<{ entity: Entity; detail: string | null }, 'entity'>;

export const EntityNode = memo(function EntityNode({ data: { entity, detail } }: NodeProps<EntityNodeType>) {
  const kind = kindName(entity);
  const isOwned = entity.ownerId !== null;
  const text = isOwned ? entity.context : [kind, entity.context ?? detail].filter(Boolean).join(' · ');
  return (
    <div className={styles.node} data-category={entity.category} title={`${kind} ${entity.id}`}>
      <Handle type="target" position={Position.Left} className={styles.handle} isConnectable={false} />
      <CategoryIcon category={entity.category} size={isOwned ? 15 : 18} />
      <div className={styles.nodeText}>
        <div className={styles.nodeName}>{entity.name}</div>
        <div className={styles.nodeDetail}>{text}</div>
      </div>
      <Handle type="source" position={Position.Right} className={styles.handle} isConnectable={false} />
    </div>
  );
});
