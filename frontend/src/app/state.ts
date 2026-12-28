// What the user looks at. The report itself never changes.
import { projectImpact, type ImpactView } from '../graph/impact';
import { DEFAULT_VIEW, dependenciesBetween, objectFor, type Mode, type View } from '../graph/projection';
import type { Level } from '../model/impact';
import type { Category, ReportIndex } from '../model/index';
import type { Dependency, DependencyType, ImpactResult } from '../model/schema';

export type Selection =
  | { readonly kind: 'entity'; readonly id: string }
  /** The dependencies between two objects of the graph, maybe with one to point out. */
  | { readonly kind: 'connection'; readonly source: string; readonly target: string; readonly dependencyId: string | null };

/** The results of the impact analysis that belong to the report. */
export interface ImpactResults {
  readonly byTarget: ReadonlyMap<string, ImpactResult>;
  /** The target to begin with. */
  readonly initialTarget: string | null;
  /** Why results that should exist cannot be shown. */
  readonly problem: string | null;
}

/** An object to bring into sight. The number tells equal requests apart. */
export interface Reveal {
  readonly id: string;
  readonly request: number;
}

/**
 * The entity is affected by the target, or an object of the graph that a path
 * leads through. Only an affected entity has steps and can have the graph for its
 * path alone. `keepConsistent` takes care of this after every change.
 */
export interface ImpactState extends ImpactView {
  readonly target: string | null;
  readonly reveal: Reveal | null;
}

export interface ExplorerState {
  readonly index: ReportIndex | null;
  /** The name of the project, or of the file if the project has none. */
  readonly title: string;
  readonly view: View;
  readonly selection: Selection | null;
  /** The center and the size of the neighborhood in graphs that are too large. */
  readonly center: string | null;
  readonly steps: number;
  /** A neighbor of the center that is shown even if there are too many. */
  readonly companion: string | null;
  readonly reveal: Reveal | null;
  /**
   * Whether the page shows the impact analysis and not the dependencies. Each of
   * them keeps its own state while the user looks at the other one.
   */
  readonly showsImpact: boolean;
  readonly impact: ImpactState;
  readonly impacts: ImpactResults;
}

const INITIAL_IMPACT: ImpactState = { target: null, entityId: null, step: null, onlyPath: false, hiddenLevels: new Set(), reveal: null };

export const INITIAL_STATE: ExplorerState = {
  index: null,
  title: '',
  view: DEFAULT_VIEW,
  selection: null,
  center: null,
  companion: null,
  steps: 1,
  reveal: null,
  showsImpact: false,
  impact: INITIAL_IMPACT,
  impacts: { byTarget: new Map(), initialTarget: null, problem: null },
};

export type Action =
  | { readonly type: 'open'; readonly index: ReportIndex; readonly fileName: string; readonly impacts?: ImpactResults | undefined }
  | { readonly type: 'mode'; readonly mode: Mode }
  | { readonly type: 'category'; readonly category: Category }
  | { readonly type: 'dependencyType'; readonly dependencyType: DependencyType }
  | { readonly type: 'steps'; readonly steps: number }
  | { readonly type: 'select'; readonly selection: Selection | null }
  /** Selects an entity and makes sure that it is an object of the graph. */
  | { readonly type: 'show'; readonly id: string }
  | { readonly type: 'showDependency'; readonly id: string }
  /** Shows the impact analysis as the user left it. */
  | { readonly type: 'showImpact' }
  | { readonly type: 'analyzeImpact'; readonly target: string }
  /** Chooses an object of the impact analysis, maybe to bring it into sight. */
  | { readonly type: 'choose'; readonly id: string | null; readonly step?: number; readonly isRevealed?: boolean }
  /** Chooses a step of the path and brings the object at its end into sight. */
  | { readonly type: 'step'; readonly step: number; readonly id: string }
  | { readonly type: 'level'; readonly level: Level }
  | { readonly type: 'onlyPath'; readonly onlyPath: boolean };

export function reduce(state: ExplorerState, action: Action): ExplorerState {
  const { index, view } = state;
  if (action.type === 'open') {
    const { project, impact } = action.index.report;
    const opened = { ...INITIAL_STATE, index: action.index, title: project.name ?? action.fileName };
    if (!impact) {
      return action.impacts ? { ...opened, impacts: action.impacts } : opened;
    }
    // Whoever opens the report of an impact analysis wants to see it.
    return reduce({ ...opened, impacts: { byTarget: new Map([[impact.target, impact]]), initialTarget: impact.target, problem: null } }, { type: 'showImpact' });
  }
  if (!index) {
    return state;
  }
  switch (action.type) {
    case 'mode': {
      if (state.showsImpact && action.mode === view.mode) {
        // An object that was shown before must not come into sight again.
        return { ...state, showsImpact: false, reveal: null };
      }
      const next = { ...view, mode: action.mode };
      const selection = translate(index, state, next);
      const center = objectFor(index, state.center ?? '', action.mode)?.id ?? null;
      return { ...state, view: next, selection, ...focus(center, selection), showsImpact: false, reveal: state.showsImpact ? null : state.reveal };
    }
    case 'category':
      return { ...state, view: { ...view, categories: toggle(view.categories, action.category) } };
    case 'dependencyType':
      return { ...state, view: { ...view, types: toggle(view.types, action.dependencyType) } };
    case 'steps':
      return { ...state, steps: action.steps };
    case 'select':
      return { ...state, selection: action.selection };
    case 'show': {
      const entity = index.byId.get(action.id);
      if (!entity) {
        return state;
      }
      const mode = entity.ownerId === null ? view.mode : 'detailed';
      return {
        ...state,
        view: { ...view, mode, categories: new Set(view.categories).add(entity.category) },
        selection: { kind: 'entity', id: entity.id },
        center: entity.id,
        companion: null,
        reveal: request(state.reveal, entity.id),
        showsImpact: false,
      };
    }
    case 'showDependency': {
      const dependency = index.dependencyById.get(action.id);
      if (!dependency) {
        return state;
      }
      const ends = (mode: Mode) => [objectFor(index, dependency.source, mode), objectFor(index, dependency.target, mode)] as const;
      // An internal call has a connection only in the detailed mode.
      const mode = ends(view.mode)[0] === ends(view.mode)[1] ? 'detailed' : view.mode;
      const [source, target] = ends(mode);
      if (!source || !target) {
        return state;
      }
      return {
        ...state,
        view: { mode, categories: new Set(view.categories).add(source.category).add(target.category), types: new Set(view.types).add(dependency.type) },
        selection: { kind: 'connection', source: source.id, target: target.id, dependencyId: dependency.id },
        center: source.id,
        companion: target.id,
        reveal: request(state.reveal, source.id),
        showsImpact: false,
      };
    }
    case 'showImpact': {
      const target = state.impact.target ?? state.impacts.initialTarget ?? (state.selection?.kind === 'entity' ? state.selection.id : null);
      return state.showsImpact ? state : { ...state, showsImpact: true, impact: { ...state.impact, target, reveal: null } };
    }
    case 'analyzeImpact': {
      const { target } = action;
      const { impact } = state;
      if (target === impact.target) {
        return { ...state, showsImpact: true, impact: { ...impact, reveal: state.showsImpact ? impact.reveal : null } };
      }
      // The same entity can be affected by both targets, but on another path.
      const isAffected = state.impacts.byTarget.get(target)?.items.some(({ entityId }) => entityId === impact.entityId) ?? false;
      return { ...state, showsImpact: true, impact: { ...INITIAL_IMPACT, target, entityId: isAffected ? impact.entityId : null, onlyPath: isAffected && impact.onlyPath } };
    }
    case 'choose': {
      const { id, step = null, isRevealed = false } = action;
      const { impact } = state;
      return keepConsistent(index, { ...state, impact: { ...impact, entityId: id, step, reveal: isRevealed && id !== null ? request(impact.reveal, id) : impact.reveal } });
    }
    case 'step':
      return keepConsistent(index, { ...state, impact: { ...state.impact, step: action.step, reveal: request(state.impact.reveal, action.id) } });
    case 'level':
      return keepConsistent(index, { ...state, impact: { ...state.impact, hiddenLevels: toggle(state.impact.hiddenLevels, action.level) } });
    case 'onlyPath':
      return keepConsistent(index, { ...state, impact: { ...state.impact, onlyPath: action.onlyPath } });
  }
}

/** Ends a choice that the graph does not contain, and a single path without an affected entity. */
function keepConsistent(index: ReportIndex, state: ExplorerState): ExplorerState {
  const { impact, impacts } = state;
  const { target, entityId } = impact;
  const result = target === null ? undefined : impacts.byTarget.get(target);
  if (result?.items.some((item) => item.entityId === entityId)) {
    return state;
  }
  const allPaths = { ...impact, step: null, onlyPath: false };
  const isBetween = result !== undefined && entityId !== null && projectImpact(index, result, allPaths).details.get(entityId)?.role === 'between';
  return { ...state, impact: isBetween ? allPaths : { ...allPaths, entityId: null } };
}

function request(last: Reveal | null, id: string): Reveal {
  return { id, request: (last?.request ?? 0) + 1 };
}

/**
 * Keeps the selection in another view, where a connection has other ends. Its
 * dependencies can belong to several connections there. The chosen dependency
 * decides, or else the first one, but a hidden one only if all are hidden.
 */
function translate(index: ReportIndex, { selection, view }: ExplorerState, next: View): Selection | null {
  if (selection?.kind !== 'connection') {
    return selection;
  }
  const dependencies = dependenciesBetween(index, selection.source, selection.target, view.mode);
  const chosen = dependencies.find(({ id }) => id === selection.dependencyId);
  const dependency = chosen && isVisible(index, chosen, next) ? chosen : (dependencies.find((item) => isVisible(index, item, next)) ?? chosen ?? dependencies[0]);
  const source = dependency && objectFor(index, dependency.source, next.mode);
  const target = dependency && objectFor(index, dependency.target, next.mode);
  if (!source || !target) {
    return null;
  }
  return source === target && dependency.target !== target.id
    ? { kind: 'entity', id: source.id }
    : { kind: 'connection', source: source.id, target: target.id, dependencyId: dependency === chosen ? chosen.id : null };
}

/** Whether the filters show a dependency and the objects at its ends. */
function isVisible(index: ReportIndex, { source, target, type }: Dependency, { mode, categories, types }: View): boolean {
  return types.has(type) && [source, target].every((id) => categories.has(objectFor(index, id, mode)?.category ?? 'external'));
}

/** Makes sure that a neighborhood contains the selected connection. */
function focus(center: string | null, selection: Selection | null): Pick<ExplorerState, 'center' | 'companion'> {
  if (selection?.kind !== 'connection') {
    return { center, companion: null };
  }
  const { source, target } = selection;
  return center === target ? { center, companion: source } : { center: source, companion: target };
}

function toggle<T>(set: ReadonlySet<T>, value: T): ReadonlySet<T> {
  const changed = new Set(set);
  if (!changed.delete(value)) {
    changed.add(value);
  }
  return changed;
}
