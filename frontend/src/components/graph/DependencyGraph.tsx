import { useCallback, useMemo, useState, type Dispatch, type ReactNode } from 'react';
import type { Action, ExplorerState } from '../../app/state';
import { EMPTY_LAYOUT, sizeOf } from '../../graph/layout';
import { connectionId, objectFor, type Connection } from '../../graph/projection';
import type { Drawing } from '../../graph/useGraph';
import type { ReportIndex } from '../../model/index';
import { count, kindName } from '../common/kinds';
import { GraphCanvas, type Card } from './GraphCanvas';

/**
 * A neighborhood can be a long column, of which a part that is readable is better
 * than the whole.
 */
export const SMALLEST_ZOOM = { complete: 0.35, part: 0.5 };

const NOTHING: Drawing = { projection: { objects: [], connections: [], ownerships: [], internal: new Map(), hiddenObjects: 0 }, layout: EMPTY_LAYOUT, isCurrent: false };

interface Props {
  readonly index: ReportIndex;
  readonly state: ExplorerState;
  readonly dispatch: Dispatch<Action>;
  /** Null while there is nothing to show. The toolbar stays, and so does the focus of the keyboard. */
  readonly drawing: Drawing | null;
  /** Whether the graph shows only the neighborhood of an object. */
  readonly isNeighborhood: boolean;
  /** More controls at the start of the toolbar. */
  readonly children: ReactNode;
}

export function DependencyGraph({ index, state, dispatch, drawing, isNeighborhood, children }: Props) {
  const { projection, layout, isCurrent } = drawing ?? NOTHING;
  const { selection, view, reveal } = state;
  // A connection that is gone cannot tell that the pointer left it.
  const [hover, setHover] = useState<{ projection: object; id: string | null } | null>(null);
  const hovered = hover?.projection === projection ? hover.id : null;
  const setHovered = useCallback((id: string | null) => setHover({ projection, id }), [projection]);

  // The object that stands for the selection, or the selected connection.
  const activeNode = selection?.kind === 'entity' ? (objectFor(index, selection.id, view.mode)?.id ?? null) : null;
  const activeEdge = selection?.kind === 'connection' ? connectionId(selection.source, selection.target) : null;

  /** What stays bright; null if nothing is selected or under the pointer. */
  const bright = useMemo(() => {
    const nodes = new Set<string>();
    const edges = new Set<string>();
    for (const { id, source, target } of projection.connections) {
      if (id === activeEdge || id === hovered || source === activeNode || target === activeNode) {
        nodes.add(source).add(target);
        edges.add(id);
      }
    }
    if (activeNode !== null && projection.objects.some(({ id }) => id === activeNode)) {
      nodes.add(activeNode);
      for (const { id, owner, member } of projection.ownerships) {
        if (owner === activeNode || member === activeNode) {
          nodes.add(owner).add(member);
          edges.add(id);
        }
      }
    }
    return nodes.size > 0 ? { nodes, edges } : null;
  }, [projection, activeEdge, activeNode, hovered]);

  const cards = useMemo(
    () =>
      new Map(
        projection.objects.map((entity): [string, Card] => {
          const members = index.members.get(entity.id)?.length ?? 0;
          const detail = members > 0 ? count(members, entity.kind === 'table' ? 'column' : 'procedure') : null;
          return [entity.id, { type: 'entity', data: { entity, detail }, size: sizeOf(entity), label: `${kindName(entity)} ${entity.name}` }];
        }),
      ),
    [projection.objects, index],
  );

  const select = useCallback(
    ({ source, target }: Connection) => dispatch({ type: 'select', selection: { kind: 'connection', source, target, dependencyId: null } }),
    [dispatch],
  );
  const selectObject = useCallback((id: string) => dispatch({ type: 'select', selection: { kind: 'entity', id } }), [dispatch]);

  return (
    <GraphCanvas
      label="Dependency graph"
      diagram={projection}
      layout={layout}
      isCurrent={isCurrent}
      cards={cards}
      activeNode={activeNode}
      activeEdge={activeEdge}
      bright={bright}
      smallestZoom={isNeighborhood ? SMALLEST_ZOOM.part : SMALLEST_ZOOM.complete}
      focus={selection?.kind === 'connection' ? selection.source : activeNode}
      reveal={reveal}
      onSelectObject={selectObject}
      onSelectConnection={select}
      onHover={setHovered}
      onClear={() => dispatch({ type: 'select', selection: null })}
    >
      {children}
    </GraphCanvas>
  );
}
