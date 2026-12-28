import { useCallback, useMemo, useState, type Dispatch, type ReactNode } from 'react';
import type { Action, ImpactState } from '../../app/state';
import { arrangementOf, CARD, edgeOf, locate, type ImpactGraph } from '../../graph/impact';
import type { Connection } from '../../graph/projection';
import type { Drawing } from '../../graph/useGraph';
import type { Step } from '../../model/impact';
import type { ReportIndex } from '../../model/index';
import type { ImpactResult } from '../../model/schema';
import { kindName } from '../common/kinds';
import { SMALLEST_ZOOM } from '../graph/DependencyGraph';
import { GraphCanvas, type Card } from '../graph/GraphCanvas';
import { reasonOf } from '../graph/ImpactNode';

interface Props {
  readonly index: ReportIndex;
  readonly result: ImpactResult;
  readonly impact: ImpactState;
  readonly steps: readonly Step[] | null;
  readonly drawing: Drawing<ImpactGraph>;
  readonly dispatch: Dispatch<Action>;
  /** More controls at the start of the toolbar. */
  readonly children: ReactNode;
}

export function ImpactGraphView({ index, result, impact, steps, drawing, dispatch, children }: Props) {
  const { projection, layout } = drawing;
  const { entityId, step } = impact;
  const [hovered, setHovered] = useState<string | null>(null);

  const bright = useMemo(() => {
    const nodes = new Set<string>();
    const edges = new Set<string>();
    for (const item of steps ?? []) {
      nodes.add(item.from).add(item.to);
      edges.add(edgeOf(item));
    }
    const connection = projection.connections.find(({ id }) => id === hovered);
    if (connection) {
      nodes.add(connection.source).add(connection.target);
      edges.add(connection.id);
    }
    return nodes.size > 0 ? { nodes, edges } : null;
  }, [projection, steps, hovered]);

  const cards = useMemo(() => {
    const { direction } = arrangementOf(projection);
    return new Map(
      [...projection.details].map(([id, object]): [string, Card] => {
        const { entity, distance } = object;
        const label = `${kindName(entity)}, ${reasonOf(object)}${distance === null ? '' : `, distance ${distance}`}: ${entity.name}`;
        return [id, { type: 'impact', data: { object, direction }, size: CARD, label }];
      }),
    );
  }, [projection]);

  const chosenStep = step === null ? undefined : steps?.[step];
  const choose = useCallback((id: string | null) => dispatch({ type: 'choose', id: id === result.target ? null : id }), [dispatch, result.target]);
  const chooseStep = useCallback(
    (connection: Connection) => {
      const place = locate(index, result, connection, entityId);
      if (place) {
        dispatch({ type: 'choose', ...place });
      }
    },
    [index, result, entityId, dispatch],
  );
  return (
    <GraphCanvas
      label="Impact graph"
      isImpact
      diagram={projection}
      layout={layout}
      cards={cards}
      activeNode={entityId}
      activeEdge={chosenStep ? edgeOf(chosenStep) : null}
      bright={bright}
      smallestZoom={projection.omitted > 0 || projection.part ? SMALLEST_ZOOM.part : SMALLEST_ZOOM.complete}
      start={result.target}
      reveal={impact.reveal}
      onSelectObject={choose}
      onSelectConnection={chooseStep}
      onHover={setHovered}
      onClear={() => choose(null)}
    >
      {children}
    </GraphCanvas>
  );
}
