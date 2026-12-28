import { useEffect, useMemo, useState } from 'react';
import { record } from '../app/measure';
import type { ExplorerState } from '../app/state';
import type { ReportIndex } from '../model/index';
import { DEPENDENCY_TYPES, type ImpactResult } from '../model/schema';
import { elk } from './elk';
import { projectImpact, relevantView, type ImpactGraph, type ImpactView } from './impact';
import { arrange, type Arrangement, type Layout } from './layout';
import { isTooLarge, MAX_NEIGHBORHOOD, mostConnected, neighborhood, project, restrict, type Diagram, type Mode, type Projection } from './projection';

const ALL_TYPES = new Set(DEPENDENCY_TYPES);

export interface Neighbors {
  readonly center: string;
  readonly omitted: number;
  readonly total: number;
}

export interface Graph {
  readonly shown: Projection;
  /** Set if the graph is too large and shows only a neighborhood. */
  readonly neighbors: Neighbors | null;
  /** Decides the places. It can contain connections that the filters hide, so it is never shown. */
  readonly layoutInput: Projection;
}

export function useGraph(index: ReportIndex, { view, center, companion, steps }: ExplorerState): Graph {
  const { mode, categories, types } = view;
  // Types of dependencies have no influence on the layout, so objects stay where
  // they are when the user changes this filter.
  const complete = useMemo(() => {
    const start = performance.now();
    const projection = project(index, { mode, categories, types: ALL_TYPES });
    record('projection', start);
    return projection;
  }, [index, mode, categories]);
  const filtered = useMemo(() => (types.size === ALL_TYPES.size ? complete : project(index, { mode, categories, types })), [index, mode, categories, types, complete]);
  return useMemo(() => {
    if (!isTooLarge(complete)) {
      return { shown: filtered, neighbors: null, layoutInput: complete };
    }
    const middle = filtered.objects.some(({ id }) => id === center) ? center : mostConnected(filtered);
    const shown = neighborhood(filtered, middle ?? '', steps, MAX_NEIGHBORHOOD, companion);
    return { shown, neighbors: { center: middle ?? '', omitted: shown.omittedNeighbors, total: complete.objects.length }, layoutInput: shown };
  }, [filtered, complete, center, companion, steps]);
}

export function useImpactGraph(index: ReportIndex, result: ImpactResult, view: ImpactView): ImpactGraph {
  const { entityId, step, onlyPath, hiddenLevels } = useMemo(() => relevantView(index, result, view), [index, result, view]);
  return useMemo(() => {
    const start = performance.now();
    const graph = projectImpact(index, result, { entityId, step, onlyPath, hiddenLevels });
    record('impact', start);
    return graph;
  }, [index, result, entityId, step, onlyPath, hiddenLevels]);
}

export interface Drawing<D extends Diagram = Projection> {
  readonly projection: D;
  readonly layout: Layout;
  /** Whether it belongs to the current view. Otherwise a new layout is on its way. */
  readonly isCurrent: boolean;
}

/** The last layout that ended, well or not. */
interface Finished<D> {
  readonly subject: object;
  readonly view: string;
  readonly input: D;
  readonly outcome: { readonly layout: Layout } | { readonly error: string };
}

/**
 * Returns the last finished layout of a subject in one view, for example of a
 * report in the overview, with the diagram that it was made for. After a smaller
 * change, like a filter, it is one step behind for a moment. It never belongs to
 * another subject or view, whose objects and connections have another meaning.
 * None is left if the layout fails.
 */
export function useDrawing<D extends Diagram>(subject: object, view: string, layoutInput: D, arrangement?: Arrangement): { drawing: Drawing<D> | null; error: string | null } {
  const [last, setLast] = useState<Finished<D> | null>(null);
  useEffect(() => {
    let isCurrent = true;
    const start = performance.now();
    arrange(elk, layoutInput, arrangement).then(
      (layout) => {
        if (isCurrent) {
          record('layout', start);
          setLast({ subject, view, input: layoutInput, outcome: { layout } });
        }
      },
      (reason: unknown) => {
        if (isCurrent) {
          setLast({ subject, view, input: layoutInput, outcome: { error: reason instanceof Error ? reason.message : String(reason) } });
        }
      },
    );
    return () => {
      isCurrent = false;
    };
  }, [subject, view, layoutInput, arrangement]);
  const finished = last?.subject === subject && last.view === view ? last : null;
  const drawing = useMemo(() => {
    if (!finished || !('layout' in finished.outcome)) {
      return null;
    }
    return { projection: finished.input, layout: finished.outcome.layout, isCurrent: finished.input === layoutInput };
  }, [finished, layoutInput]);
  const error = finished && 'error' in finished.outcome && finished.input === layoutInput ? finished.outcome.error : null;
  return { drawing, error };
}

/**
 * Returns the drawing of a graph. Until a new layout is ready, it contains only
 * what the filters allow now and what already has a place. So everything that the
 * user can select is a part of the current graph, as the inspector describes it.
 */
export function useGraphDrawing(index: ReportIndex, mode: Mode, { shown, layoutInput }: Graph): { drawing: Drawing | null; error: string | null } {
  const { drawing: last, error } = useDrawing(index, mode, layoutInput);
  const drawing = useMemo(() => {
    if (!last || last.isCurrent) {
      return last && { ...last, projection: shown };
    }
    const projection = restrict(shown, (id) => last.layout.positions.has(id));
    return projection.objects.length > 0 ? { ...last, projection } : null;
  }, [last, shown]);
  return { drawing, error };
}
