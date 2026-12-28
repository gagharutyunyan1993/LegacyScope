import { useEffect, useMemo, useState } from 'react';
import { record } from '../app/measure';
import type { ExplorerState } from '../app/state';
import type { ReportIndex } from '../model/index';
import { DEPENDENCY_TYPES } from '../model/schema';
import { elk } from './elk';
import { arrange, type Layout } from './layout';
import { isTooLarge, MAX_NEIGHBORHOOD, mostConnected, neighborhood, project, type Projection } from './projection';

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

export interface Drawing {
  readonly projection: Projection;
  readonly layout: Layout;
}

/**
 * Returns the last finished drawing. After a change of the view, it is one step
 * behind for a moment. It never shows another report.
 */
export function useDrawing(index: ReportIndex, { shown, layoutInput }: Graph): { drawing: Drawing | null; error: string | null } {
  const [finished, setFinished] = useState<{ index: ReportIndex; input: Projection; layout: Layout } | null>(null);
  const [error, setError] = useState<string | null>(null);
  useEffect(() => {
    let isCurrent = true;
    const start = performance.now();
    arrange(elk, layoutInput).then(
      (layout) => {
        if (isCurrent) {
          record('layout', start);
          setError(null);
          setFinished({ index, input: layoutInput, layout });
        }
      },
      (reason: unknown) => {
        if (isCurrent) {
          setError(reason instanceof Error ? reason.message : String(reason));
        }
      },
    );
    return () => {
      isCurrent = false;
    };
  }, [index, layoutInput]);
  const drawing = useMemo(
    () => (finished?.index === index ? { projection: finished.input === layoutInput ? shown : finished.input, layout: finished.layout } : null),
    [finished, index, layoutInput, shown],
  );
  return { drawing, error };
}
