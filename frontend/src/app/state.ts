// What the user looks at. The report itself never changes.
import { DEFAULT_VIEW, dependenciesBetween, objectFor, type Mode, type View } from '../graph/projection';
import type { Category, ReportIndex } from '../model/index';
import type { Dependency, DependencyType } from '../model/schema';

export type Selection =
  | { readonly kind: 'entity'; readonly id: string }
  /** The dependencies between two objects of the graph, maybe with one to point out. */
  | { readonly kind: 'connection'; readonly source: string; readonly target: string; readonly dependencyId: string | null };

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
  /** The object to bring into sight. The number tells equal requests apart. */
  readonly reveal: { readonly id: string; readonly request: number } | null;
}

export const INITIAL_STATE: ExplorerState = {
  index: null,
  title: '',
  view: DEFAULT_VIEW,
  selection: null,
  center: null,
  companion: null,
  steps: 1,
  reveal: null,
};

export type Action =
  | { readonly type: 'open'; readonly index: ReportIndex; readonly fileName: string }
  | { readonly type: 'mode'; readonly mode: Mode }
  | { readonly type: 'category'; readonly category: Category }
  | { readonly type: 'dependencyType'; readonly dependencyType: DependencyType }
  | { readonly type: 'steps'; readonly steps: number }
  | { readonly type: 'select'; readonly selection: Selection | null }
  /** Selects an entity and makes sure that it is an object of the graph. */
  | { readonly type: 'show'; readonly id: string }
  | { readonly type: 'showDependency'; readonly id: string };

export function reduce(state: ExplorerState, action: Action): ExplorerState {
  const { index, view } = state;
  if (action.type === 'open') {
    return { ...INITIAL_STATE, index: action.index, title: action.index.report.project.name ?? action.fileName };
  }
  if (!index) {
    return state;
  }
  switch (action.type) {
    case 'mode': {
      const next = { ...view, mode: action.mode };
      const selection = translate(index, state, next);
      const center = objectFor(index, state.center ?? '', action.mode)?.id ?? null;
      return { ...state, view: next, selection, ...focus(center, selection) };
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
        reveal: { id: entity.id, request: (state.reveal?.request ?? 0) + 1 },
      };
    }
    case 'showDependency': {
      const dependency = index.report.dependencies.find(({ id }) => id === action.id);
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
        reveal: { id: source.id, request: (state.reveal?.request ?? 0) + 1 },
      };
    }
  }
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
