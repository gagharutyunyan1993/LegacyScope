import { useEffect, useMemo, useState } from 'react';
import { record } from '../app/measure';
import type { ExplorerState } from '../app/state';
import type { ReportIndex } from '../model/index';
import { DEPENDENCY_TYPES, type ImpactResult } from '../model/schema';
import { elk } from './elk';
import { projectImpact, relevantView, type ImpactGraph, type ImpactView } from './impact';
import { arrange, type Arrangement, type Layout } from './layout';
import { isTooLarge, MAX_NEIGHBORHOOD, mostConnected, neighborhood, project, type Diagram, type Projection } from './projection';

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
}

/**
 * Returns the last finished drawing. After a change of the view, it is one step
 * behind for a moment. It never shows another report.
 */
export function useDrawing<D extends Diagram>(index: ReportIndex, { shown, layoutInput }: { shown: D; layoutInput: D }, arrangement?: Arrangement): { drawing: Drawing<D> | null; error: string | null } {
  const [finished, setFinished] = useState<{ index: ReportIndex; input: D; layout: Layout } | null>(null);
  const [error, setError] = useState<string | null>(null);
  useEffect(() => {
    let isCurrent = true;
    const start = performance.now();
    arrange(elk, layoutInput, arrangement).then(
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
  }, [index, layoutInput, arrangement]);
  const drawing = useMemo(
    () => (finished?.index === index ? { projection: finished.input === layoutInput ? shown : finished.input, layout: finished.layout } : null),
    [finished, index, layoutInput, shown],
  );
  return { drawing, error };
}
