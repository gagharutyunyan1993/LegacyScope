import { MarkerType, ReactFlow, ReactFlowProvider, useReactFlow, useViewport, type EdgeChangeset, type NodeChangeset } from '@xyflow/react';
import { Maximize, Minus, Plus, RotateCcw } from 'lucide-react';
import { useCallback, useEffect, useMemo, useRef, useState, type Dispatch, type ReactNode } from 'react';
import { record } from '../../app/measure';
import type { Action, ExplorerState } from '../../app/state';
import { isAmbiguous, sizeOf, type Point } from '../../graph/layout';
import { connectionId, objectFor, type Connection } from '../../graph/projection';
import type { Drawing } from '../../graph/useGraph';
import type { ReportIndex } from '../../model/index';
import common from '../common/common.module.css';
import { count, kindName } from '../common/kinds';
import { ConnectionEdge, OwnershipEdge, type ConnectionEdgeType, type OwnershipEdgeType } from './edges';
import { EntityNode, type EntityNodeType } from './EntityNode';
import styles from './graph.module.css';

type GraphEdge = ConnectionEdgeType | OwnershipEdgeType;

const nodeTypes = { entity: EntityNode };
const edgeTypes = { connection: ConnectionEdge, ownership: OwnershipEdge };
const FIT = { padding: '28px', maxZoom: 1.1 } as const;
/**
 * Without a request of the user, the graph does not get too small. A neighborhood
 * can be a long column, of which a part that is readable is better than the whole.
 */
const SMALLEST = { graph: 0.35, neighborhood: 0.5 };
const NO_MOVES: ReadonlyMap<string, Point> = new Map();
const LABELS = {
  'node.a11yDescription.default': 'Press Enter to select this object, and Escape to reset the selection.',
  'node.a11yDescription.keyboardDisabled': 'Press Enter to select this object, the arrow keys to move it, and Escape to reset the selection.',
  'edge.a11yDescription.default': 'Press Enter to show the evidence of this connection.',
};

interface Props {
  readonly index: ReportIndex;
  readonly state: ExplorerState;
  readonly dispatch: Dispatch<Action>;
  readonly drawing: Drawing;
  /** Whether the graph shows only the neighborhood of an object. */
  readonly isNeighborhood: boolean;
  /** More controls at the start of the toolbar. */
  readonly children: ReactNode;
}

export function DependencyGraph(props: Props) {
  return (
    <ReactFlowProvider>
      <Canvas {...props} />
    </ReactFlowProvider>
  );
}

function Canvas({ index, state, dispatch, drawing, isNeighborhood, children }: Props) {
  const { projection, layout } = drawing;
  const { selection, view, reveal } = state;
  const flow = useReactFlow<EntityNodeType, GraphEdge>();
  const canvas = useRef<HTMLDivElement>(null);
  const [hovered, setHovered] = useState<string | null>(null);
  // Positions that the user changed belong to one layout.
  const [moves, setMoves] = useState({ layout, positions: NO_MOVES });
  const moved = moves.layout === layout ? moves.positions : NO_MOVES;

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

  const data = useMemo(
    () =>
      new Map(
        projection.objects.map((entity) => {
          const members = index.members.get(entity.id)?.length ?? 0;
          const detail = members > 0 ? count(members, entity.kind === 'table' ? 'column' : 'procedure') : null;
          return [entity.id, { entity, detail }];
        }),
      ),
    [projection.objects, index],
  );

  const nodes = useMemo(
    () =>
      projection.objects.flatMap((entity): EntityNodeType[] => {
        const position = moved.get(entity.id) ?? layout.positions.get(entity.id);
        const nodeData = data.get(entity.id);
        return position && nodeData
          ? [
              {
                id: entity.id,
                type: 'entity',
                position: { ...position },
                ...sizeOf(entity),
                data: nodeData,
                selected: entity.id === activeNode,
                className: bright && !bright.nodes.has(entity.id) ? (styles.dimmed ?? '') : '',
                ariaLabel: `${kindName(entity)} ${entity.name}`,
              },
            ]
          : [];
      }),
    [projection.objects, layout, moved, data, activeNode, bright],
  );

  const select = useCallback(
    ({ source, target }: Connection) => dispatch({ type: 'select', selection: { kind: 'connection', source, target, dependencyId: null } }),
    [dispatch],
  );

  const edges = useMemo(() => {
    const routeOf = (id: string, a: string, b: string) => (moved.has(a) || moved.has(b) ? null : (layout.routes.get(id) ?? null));
    const classOf = (id: string, ...names: (string | undefined | false)[]) => [...names, bright && (bright.edges.has(id) ? styles.bright : styles.dimmed)].filter(Boolean).join(' ');
    return [
      ...projection.ownerships.map(
        ({ id, owner, member }): GraphEdge => ({
          id,
          type: 'ownership',
          source: owner,
          target: member,
          data: { route: routeOf(id, owner, member) },
          className: classOf(id, styles.ownership),
          selectable: false,
          focusable: false,
        }),
      ),
      ...projection.connections.map((connection): GraphEdge => {
        const { id, source, target, dependencies } = connection;
        const tone = !bright ? 'normal' : bright.edges.has(id) ? 'bright' : 'dimmed';
        return {
          id,
          type: 'connection',
          source,
          target,
          data: { connection, route: routeOf(id, source, target), tone, onSelect: select, onHover: setHovered },
          className: classOf(id, styles.connection, isAmbiguous(connection) && styles.ambiguous),
          selected: id === activeEdge,
          markerEnd: { type: MarkerType.ArrowClosed, color: tone === 'bright' ? 'var(--accent)' : 'var(--line)', width: 16, height: 16 },
          ariaLabel: `${data.get(source)?.entity.name} to ${data.get(target)?.entity.name}, ${count(dependencies.length, 'dependency')}`,
          zIndex: tone === 'bright' ? 1 : 0,
        };
      }),
    ];
  }, [projection, layout, moved, bright, activeEdge, data, select]);

  const onNodesChange = useCallback(
    (changes: NodeChangeset<EntityNodeType>) => {
      const positions = changes.getByType('position').flatMap(({ id, position }) => (position ? [[id, position] as const] : []));
      if (positions.length > 0) {
        setMoves((old) => ({ layout, positions: new Map([...(old.layout === layout ? old.positions : []), ...positions]) }));
      }
      const selected = changes.getByType('select').find((change) => change.selected);
      if (selected) {
        dispatch({ type: 'select', selection: { kind: 'entity', id: selected.id } });
      }
    },
    [layout, dispatch],
  );

  const onEdgesChange = useCallback(
    (changes: EdgeChangeset<GraphEdge>) => {
      const selected = changes.getByType('select').find((change) => change.selected);
      const connection = selected && projection.connections.find(({ id }) => id === selected.id);
      if (connection) {
        select(connection);
      }
    },
    [projection, select],
  );

  // Whether the graph still fits as the last call of fitView left it.
  const isFitted = useRef(true);
  const fit = useCallback(() => {
    isFitted.current = true;
    void flow.fitView(FIT);
  }, [flow]);
  const fitReadably = useCallback(() => {
    isFitted.current = true;
    void flow.fitView({ ...FIT, minZoom: isNeighborhood ? SMALLEST.neighborhood : SMALLEST.graph });
  }, [flow, isNeighborhood]);

  // A new layout is shown completely. A selection never comes here.
  useEffect(fitReadably, [fitReadably, layout]);

  // If panels change the area of the graph, it fits again. If the user chose
  // another view, its center stays.
  useEffect(() => {
    const element = canvas.current;
    if (!element) {
      return;
    }
    let { clientWidth: width, clientHeight: height } = element;
    const observer = new ResizeObserver(() => {
      const [dx, dy] = [(element.clientWidth - width) / 2, (element.clientHeight - height) / 2];
      ({ clientWidth: width, clientHeight: height } = element);
      if (dx === 0 && dy === 0) {
        return;
      }
      // React Flow has to notice the new size first.
      requestAnimationFrame(() => {
        if (isFitted.current) {
          fitReadably();
        } else {
          const { x, y, zoom } = flow.getViewport();
          void flow.setViewport({ x: x + dx, y: y + dy, zoom });
        }
      });
    });
    observer.observe(element);
    return () => observer.disconnect();
  }, [fitReadably, flow]);

  // An object from the search or a list comes into sight, once.
  const revealed = useRef(0);
  useEffect(() => {
    const entity = reveal && index.byId.get(reveal.id);
    const position = reveal && layout.positions.get(reveal.id);
    const area = canvas.current?.getBoundingClientRect();
    if (!reveal || !entity || !position || !area || reveal.request === revealed.current) {
      return;
    }
    revealed.current = reveal.request;
    const { width, height } = sizeOf(entity);
    const { x, y } = moved.get(reveal.id) ?? position;
    const { zoom } = flow.getViewport();
    const start = flow.flowToScreenPosition({ x, y });
    const end = flow.flowToScreenPosition({ x: x + width, y: y + height });
    const isVisible = start.x >= area.left && start.y >= area.top && end.x <= area.right && end.y <= area.bottom;
    if (!isVisible || zoom < 0.6) {
      isFitted.current = false;
      void flow.setCenter(x + width / 2, y + height / 2, { zoom: Math.max(zoom, 0.9) });
    }
  }, [flow, index, layout, moved, reveal]);

  useEffect(() => {
    const start = performance.now();
    // The second frame begins after the first one was painted.
    const frame = requestAnimationFrame(() => requestAnimationFrame(() => record('render', start)));
    return () => cancelAnimationFrame(frame);
  }, [layout]);

  return (
    <>
      <div className={styles.toolbar} role="toolbar" aria-label="Graph">
        {children}
        <ZoomButtons
          onFit={fit}
          onZoom={() => {
            isFitted.current = false;
          }}
          onReset={() => {
            setMoves({ layout, positions: NO_MOVES });
            dispatch({ type: 'select', selection: null });
            requestAnimationFrame(fit);
          }}
        />
      </div>
      <div className={styles.canvas} ref={canvas}>
        <ReactFlow
          nodes={nodes}
          edges={edges}
          nodeTypes={nodeTypes}
          edgeTypes={edgeTypes}
          onNodesChange={onNodesChange}
          onEdgesChange={onEdgesChange}
          onEdgeMouseEnter={(_, { id, type }) => type === 'connection' && setHovered(id)}
          onEdgeMouseLeave={() => setHovered(null)}
          onMoveStart={(event) => {
            // Without an event, the program moved the graph and not the user.
            if (event) {
              isFitted.current = false;
            }
          }}
          onPaneClick={() => dispatch({ type: 'select', selection: null })}
          forceColorMode="dark"
          minZoom={0.05}
          maxZoom={2.5}
          nodesConnectable={false}
          edgesReconnectable={false}
          selectNodesOnDrag={false}
          deleteKeyCode={null}
          selectionKeyCode={null}
          multiSelectionKeyCode={null}
          zIndexMode="manual"
          zoomOnDoubleClick={false}
          ariaLabelConfig={LABELS}
          aria-label="Dependency graph"
        />
      </div>
    </>
  );
}

function ZoomButtons({ onFit, onZoom, onReset }: { onFit: () => void; onZoom: () => void; onReset: () => void }) {
  const flow = useReactFlow();
  const { zoom } = useViewport();
  const change = (zoomBy: () => Promise<boolean>) => () => {
    onZoom();
    void zoomBy();
  };
  return (
    <div className={styles.zoom}>
      <button type="button" className={common.icon} aria-label="Zoom out" title="Zoom out" onClick={change(flow.zoomOut)}>
        <Minus size={15} />
      </button>
      <output className={styles.percent} aria-label="Zoom">
        {Math.round(zoom * 100)}%
      </output>
      <button type="button" className={common.icon} aria-label="Zoom in" title="Zoom in" onClick={change(flow.zoomIn)}>
        <Plus size={15} />
      </button>
      <button type="button" className={common.button} title="Show the whole graph" onClick={onFit}>
        <Maximize size={13} /> Fit
      </button>
      <button type="button" className={common.button} title="Put moved objects back and reset the selection" onClick={onReset}>
        <RotateCcw size={13} /> Reset
      </button>
    </div>
  );
}
