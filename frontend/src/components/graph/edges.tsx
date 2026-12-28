import { BaseEdge, EdgeLabelRenderer, getBezierPath, type Edge, type EdgeProps } from '@xyflow/react';
import { memo } from 'react';
import { labelOf, pathThrough, type Route } from '../../graph/layout';
import type { Connection } from '../../graph/projection';
import styles from './graph.module.css';

interface ConnectionData extends Record<string, unknown> {
  readonly connection: Connection;
  /** Missing if one of the objects was moved away from the layout. */
  readonly route: Route | null;
  readonly tone: 'bright' | 'dimmed' | 'normal';
  readonly onSelect: (connection: Connection) => void;
  readonly onHover: (id: string | null) => void;
}

export type ConnectionEdgeType = Edge<ConnectionData, 'connection'>;
export type OwnershipEdgeType = Edge<{ route: Route | null }, 'ownership'>;

export const ConnectionEdge = memo(function ConnectionEdge(props: EdgeProps<ConnectionEdgeType>) {
  const { data, markerEnd, source, target } = props;
  if (!data) {
    return null;
  }
  const { connection, route, tone, onSelect, onHover } = data;
  const line = lineOf(props, route, source === target);
  const label = labelOf(connection);
  return (
    <>
      <BaseEdge path={line.path} {...(markerEnd ? { markerEnd } : {})} interactionWidth={14} />
      {label !== null && (
        <EdgeLabelRenderer>
          <button
            type="button"
            tabIndex={-1}
            aria-hidden
            className={`nodrag nopan ${styles.label}`}
            data-tone={tone}
            data-ambiguous={label.endsWith('?')}
            style={{ transform: `translate(-50%, -50%) translate(${line.x}px, ${line.y}px)` }}
            onClick={() => onSelect(connection)}
            onMouseEnter={() => onHover(connection.id)}
            onMouseLeave={() => onHover(null)}
          >
            {label}
          </button>
        </EdgeLabelRenderer>
      )}
    </>
  );
});

export const OwnershipEdge = memo(function OwnershipEdge(props: EdgeProps<OwnershipEdgeType>) {
  return <BaseEdge path={lineOf(props, props.data?.route ?? null, false).path} interactionWidth={0} />;
});

type Ends = Pick<EdgeProps, 'sourceX' | 'sourceY' | 'targetX' | 'targetY' | 'sourcePosition' | 'targetPosition'>;

function lineOf(ends: Ends, route: Route | null, isLoop: boolean): { path: string; x: number; y: number } {
  if (route) {
    return { path: pathThrough(route.points), x: route.label?.x ?? 0, y: route.label?.y ?? 0 };
  }
  const { sourceX, sourceY, targetX, targetY } = ends;
  if (isLoop) {
    const top = sourceY - 48;
    const points = [
      { x: sourceX, y: sourceY },
      { x: sourceX + 18, y: sourceY },
      { x: sourceX + 18, y: top },
      { x: targetX - 18, y: top },
      { x: targetX - 18, y: targetY },
      { x: targetX, y: targetY },
    ];
    return { path: pathThrough(points), x: (sourceX + targetX) / 2, y: top };
  }
  const [path, x, y] = getBezierPath(ends);
  return { path, x, y };
}
