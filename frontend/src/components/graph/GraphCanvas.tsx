// Draws objects and connections, and lets the user move and choose them. It does
// not know what they mean, so all views of the application use it.
import { getNodesBounds, getViewportForBounds, MarkerType, ReactFlow, ReactFlowProvider, useReactFlow, useViewport, type EdgeChangeset, type NodeChangeset } from '@xyflow/react';
import { Maximize, Minus, Plus, RotateCcw } from 'lucide-react';
import { useCallback, useEffect, useLayoutEffect, useMemo, useRef, useState, type CSSProperties, type ReactNode } from 'react';
import { record } from '../../app/measure';
import type { Reveal } from '../../app/state';
import { EMPTY_LAYOUT, isAmbiguous, type Layout, type Point, type Size } from '../../graph/layout';
import type { Connection, Diagram } from '../../graph/projection';
import common from '../common/common.module.css';
import { count } from '../common/kinds';
import { ConnectionEdge, OwnershipEdge, type ConnectionEdgeType, type OwnershipEdgeType } from './edges';
import { EntityNode, type EntityNodeType } from './EntityNode';
import { ImpactNode, type ImpactNodeType } from './ImpactNode';
import styles from './graph.module.css';

type GraphNode = EntityNodeType | ImpactNodeType;
type GraphEdge = ConnectionEdgeType | OwnershipEdgeType;

const nodeTypes = { entity: EntityNode, impact: ImpactNode };
const edgeTypes = { connection: ConnectionEdge, ownership: OwnershipEdge };
const MARGIN = 28;
/** The user can choose every zoom between these. A graph that fits is never larger than its limit. */
const ZOOM = { min: 0.05, max: 2.5, fitted: 1.1 };
const NO_MOVES: ReadonlyMap<string, Point> = new Map();
const LABELS = {
  'node.a11yDescription.default': 'Press Enter to select this object, and Escape to reset the selection.',
  'node.a11yDescription.keyboardDisabled': 'Press Enter to select this object, the arrow keys to move it, and Escape to reset the selection.',
  'edge.a11yDescription.default': 'Press Enter to show the evidence of this connection.',
};

/** How an object looks. */
export type Card = Pick<EntityNodeType, 'type' | 'data'> & { readonly size: Size; readonly label: string } | (Pick<ImpactNodeType, 'type' | 'data'> & { readonly size: Size; readonly label: string });

export interface Highlight {
  readonly nodes: ReadonlySet<string>;
  readonly edges: ReadonlySet<string>;
}

interface Props {
  readonly label: string;
  readonly diagram: Diagram;
  readonly layout: Layout;
  /** Whether no other layout is on its way. */
  readonly isCurrent: boolean;
  readonly cards: ReadonlyMap<string, Card>;
  readonly activeNode: string | null;
  readonly activeEdge: string | null;
  /** What stays bright; null if everything looks the same. */
  readonly bright: Highlight | null;
  /** Whether the graph shows an impact, which has colors of its own. */
  readonly isImpact?: boolean;
  /** Without a request of the user, the graph does not get smaller than this. */
  readonly smallestZoom: number;
  /** The object that is in sight at first, even if the graph is too large for the area. */
  readonly start?: string;
  /** What the user looks at. It is in sight after every new layout. */
  readonly focus: string | null;
  /** An object to bring into sight once, as soon as the layout is current. */
  readonly reveal: Reveal | null;
  readonly onSelectObject: (id: string) => void;
  readonly onSelectConnection: (connection: Connection) => void;
  readonly onHover: (connectionId: string | null) => void;
  readonly onClear: () => void;
  /** More controls at the start of the toolbar. */
  readonly children: ReactNode;
}

export function GraphCanvas(props: Props) {
  return (
    <ReactFlowProvider>
      <Canvas {...props} />
    </ReactFlowProvider>
  );
}

function Canvas({ label, diagram, layout, isCurrent, cards, activeNode, activeEdge, bright, isImpact = false, smallestZoom, start, focus, reveal, onSelectObject, onSelectConnection, onHover, onClear, children }: Props) {
  const flow = useReactFlow<GraphNode, GraphEdge>();
  const canvas = useRef<HTMLDivElement>(null);
  // Positions that the user changed belong to one layout.
  const [moves, setMoves] = useState({ layout, positions: NO_MOVES });
  const moved = moves.layout === layout ? moves.positions : NO_MOVES;

  const nodes = useMemo(
    () =>
      diagram.objects.flatMap(({ id }): GraphNode[] => {
        const position = moved.get(id) ?? layout.positions.get(id);
        const card = cards.get(id);
        if (!position || !card) {
          return [];
        }
        const { size, label: ariaLabel, ...content } = card;
        return [{ id, ...content, position: { ...position }, ...size, selected: id === activeNode, className: bright && !bright.nodes.has(id) ? (styles.dimmed ?? '') : '', ariaLabel }];
      }),
    [diagram.objects, layout, moved, cards, activeNode, bright],
  );

  const edges = useMemo(() => {
    const routeOf = (id: string, a: string, b: string) => (moved.has(a) || moved.has(b) ? null : (layout.routes.get(id) ?? null));
    const classOf = (id: string, ...names: (string | undefined | false)[]) => [...names, bright && (bright.edges.has(id) ? styles.bright : styles.dimmed)].filter(Boolean).join(' ');
    const names = new Map(diagram.objects.map(({ id, name }) => [id, name]));
    return [
      ...diagram.ownerships.map(
        ({ id, owner, member, isReversed = false }): GraphEdge => ({
          id,
          type: 'ownership',
          source: isReversed ? member : owner,
          target: isReversed ? owner : member,
          data: { route: routeOf(id, owner, member) },
          className: classOf(id, styles.ownership),
          selected: id === activeEdge,
          selectable: false,
          focusable: false,
          ariaLabel: `${names.get(owner)} owns ${names.get(member)}`,
        }),
      ),
      ...diagram.connections.map((connection): GraphEdge => {
        const { id, source, target, dependencies } = connection;
        const tone = !bright ? 'normal' : bright.edges.has(id) ? 'bright' : 'dimmed';
        const color = isImpact && isAmbiguous(connection) ? 'var(--warning)' : tone === 'bright' ? 'var(--bright)' : 'var(--line)';
        return {
          id,
          type: 'connection',
          source,
          target,
          data: { connection, route: routeOf(id, source, target), tone, onSelect: onSelectConnection, onHover },
          className: classOf(id, styles.connection, isAmbiguous(connection) && styles.ambiguous),
          selected: id === activeEdge,
          markerEnd: { type: MarkerType.ArrowClosed, color, width: 16, height: 16 },
          ariaLabel: `${names.get(source)} to ${names.get(target)}, ${count(dependencies.length, 'dependency')}`,
          zIndex: tone === 'bright' ? 1 : 0,
        };
      }),
    ];
  }, [diagram, layout, moved, bright, activeEdge, isImpact, onSelectConnection, onHover]);

  const onNodesChange = useCallback(
    (changes: NodeChangeset<GraphNode>) => {
      const positions = changes.getByType('position').flatMap(({ id, position }) => (position ? [[id, position] as const] : []));
      if (positions.length > 0) {
        setMoves((old) => ({ layout, positions: new Map([...(old.layout === layout ? old.positions : []), ...positions]) }));
      }
      const selected = changes.getByType('select').find((change) => change.selected);
      if (selected) {
        onSelectObject(selected.id);
      }
    },
    [layout, onSelectObject],
  );

  const onEdgesChange = useCallback(
    (changes: EdgeChangeset<GraphEdge>) => {
      const selected = changes.getByType('select').find((change) => change.selected);
      const connection = selected && diagram.connections.find(({ id }) => id === selected.id);
      if (connection) {
        onSelectConnection(connection);
      }
    },
    [diagram, onSelectConnection],
  );

  // For actions that must not happen again whenever one of these changes.
  const latest = useRef({ nodes, focus });
  useLayoutEffect(() => {
    latest.current = { nodes, focus };
  }, [nodes, focus]);

  // Whether the graph still fits as the program left it.
  const isFitted = useRef(true);
  /**
   * Shows the whole graph, or the part with the given object if the graph would be
   * smaller than the smallest zoom. The sizes of all cards are known, so this ends
   * at once. React Flow has "fitView" for this, but it waits for measurements and
   * can still move the graph after the promise of the call is settled.
   */
  const fitTo = useCallback(
    (smallest: number, first?: string) => {
      const area = canvas.current;
      const { nodes: all } = latest.current;
      isFitted.current = true;
      if (!area || all.length === 0) {
        return;
      }
      const { clientWidth, clientHeight } = area;
      const { x, y, zoom } = getViewportForBounds(getNodesBounds(all), clientWidth, clientHeight, smallest, ZOOM.fitted, `${MARGIN}px`);
      const node = all.find(({ id }) => id === first);
      const shift = (from: number, length: number, available: number) => Math.max(0, MARGIN - from) || Math.min(0, available - MARGIN - from - length);
      const dx = node ? shift(node.position.x * zoom + x, (node.width ?? 0) * zoom, clientWidth) : 0;
      const dy = node ? shift(node.position.y * zoom + y, (node.height ?? 0) * zoom, clientHeight) : 0;
      void flow.setViewport({ x: x + dx, y: y + dy, zoom });
    },
    [flow],
  );
  const fit = useCallback(() => fitTo(ZOOM.min), [fitTo]);

  /** Moves the graph if the object is not completely visible, or too small to read. */
  const bringIntoSight = useCallback(
    (id: string | null, smallest: number) => {
      const area = canvas.current;
      const node = latest.current.nodes.find((candidate) => candidate.id === id);
      if (!area || !node) {
        return;
      }
      const { position, width = 0, height = 0 } = node;
      const { clientWidth, clientHeight } = area;
      const { x, y, zoom } = flow.getViewport();
      const [left, top] = [position.x * zoom + x, position.y * zoom + y];
      const isVisible = left >= 0 && top >= 0 && left + width * zoom <= clientWidth && top + height * zoom <= clientHeight;
      if (!isVisible || zoom < smallest) {
        const next = Math.max(zoom, 0.9);
        isFitted.current = false;
        void flow.setViewport({ x: clientWidth / 2 - (position.x + width / 2) * next, y: clientHeight / 2 - (position.y + height / 2) * next, zoom: next });
      }
    },
    [flow],
  );

  const fitReadably = useCallback(() => {
    fitTo(smallestZoom, start);
    bringIntoSight(latest.current.focus, 0);
  }, [fitTo, bringIntoSight, smallestZoom, start]);

  // A new layout is shown completely, or the part that the user looks at. A
  // selection alone never comes here.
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
      if (isFitted.current) {
        fitReadably();
      } else {
        const { x, y, zoom } = flow.getViewport();
        void flow.setViewport({ x: x + dx, y: y + dy, zoom });
      }
    });
    observer.observe(element);
    return () => observer.disconnect();
  }, [fitReadably, flow]);

  // An object from the search or a list comes into sight, once. The request waits
  // for the current layout: in the one before, the object can be somewhere else.
  const revealed = useRef<Reveal | null>(null);
  useEffect(() => {
    if (isCurrent && reveal && reveal !== revealed.current) {
      revealed.current = reveal;
      bringIntoSight(reveal.id, 0.6);
    }
  }, [isCurrent, layout, reveal, bringIntoSight]);

  useEffect(() => {
    if (layout === EMPTY_LAYOUT) {
      return undefined;
    }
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
            onClear();
            requestAnimationFrame(fit);
          }}
        />
      </div>
      <div className={styles.canvas} ref={canvas} data-impact={isImpact || undefined} style={{ '--bright': isImpact ? 'var(--impact-path)' : 'var(--accent)' } as CSSProperties}>
        <ReactFlow
          nodes={nodes}
          edges={edges}
          nodeTypes={nodeTypes}
          edgeTypes={edgeTypes}
          onNodesChange={onNodesChange}
          onEdgesChange={onEdgesChange}
          onEdgeMouseEnter={(_, { id, type }) => type === 'connection' && onHover(id)}
          onEdgeMouseLeave={() => onHover(null)}
          onMoveStart={(event) => {
            // Without an event, the program moved the graph and not the user.
            if (event) {
              isFitted.current = false;
            }
          }}
          // Before the first layout, a click can still aim at an object of the last graph.
          onPaneClick={() => layout !== EMPTY_LAYOUT && onClear()}
          forceColorMode="dark"
          minZoom={ZOOM.min}
          maxZoom={ZOOM.max}
          nodesConnectable={false}
          edgesReconnectable={false}
          selectNodesOnDrag={false}
          deleteKeyCode={null}
          selectionKeyCode={null}
          multiSelectionKeyCode={null}
          zIndexMode="manual"
          zoomOnDoubleClick={false}
          ariaLabelConfig={LABELS}
          aria-label={label}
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
