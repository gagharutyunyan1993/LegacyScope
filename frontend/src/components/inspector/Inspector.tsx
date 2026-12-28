import { ArrowRight, ChevronRight, CircleHelp, Crosshair, PanelRightClose } from 'lucide-react';
import { Fragment, useEffect, useMemo, useRef, type Dispatch, type ReactNode } from 'react';
import type { Action, ExplorerState, Selection } from '../../app/state';
import { connectionId, dependenciesBetween, type View } from '../../graph/projection';
import type { Graph } from '../../graph/useGraph';
import type { Entity, ReportIndex } from '../../model/index';
import { relationsOf, type Relation } from '../../model/relations';
import type { Dependency, Location, SourceFile } from '../../model/schema';
import { fullName } from '../../model/search';
import common from '../common/common.module.css';
import { CategoryIcon, count, kindName, TYPE_NAMES } from '../common/kinds';
import { LongList } from '../common/LongList';
import { AnalyzeButton } from '../impact/AnalyzeButton';
import styles from './inspector.module.css';

interface Context {
  readonly index: ReportIndex;
  readonly dispatch: Dispatch<Action>;
}

interface Props extends Context {
  readonly state: ExplorerState;
  readonly graph: Graph;
  readonly onCollapse: () => void;
}

export function Inspector({ index, state, graph, dispatch, onCollapse }: Props) {
  const { selection } = state;
  const entity = selection?.kind === 'entity' ? index.byId.get(selection.id) : undefined;
  return (
    <>
      <h2 className={common.panelTitle}>
        Inspector
        <button type="button" className={common.icon} aria-label="Hide inspector" title="Hide inspector" onClick={onCollapse}>
          <PanelRightClose size={15} />
        </button>
      </h2>
      <div className={styles.content}>
        {entity ? (
          <EntityDetails key={entity.id} entity={entity} graph={graph} index={index} dispatch={dispatch} />
        ) : selection?.kind === 'connection' ? (
          <ConnectionDetails key={connectionId(selection.source, selection.target)} selection={selection} view={state.view} graph={graph} index={index} dispatch={dispatch} />
        ) : (
          <Legend />
        )}
      </div>
    </>
  );
}

const LINES: readonly { name: string; dash?: string; color: string; hasArrow: boolean }[] = [
  { name: 'Uses or calls the object at the arrow', color: 'var(--text-secondary)', hasArrow: true },
  { name: 'Several targets are possible (ambiguous)', color: 'var(--warning)', dash: '6 4', hasArrow: true },
  { name: 'Procedure of a program, column of a table', color: 'var(--text-secondary)', dash: '1 5', hasArrow: false },
];

function Legend() {
  return (
    <div className={styles.legend}>
      <p>Select an object to see its relations, or an arrow to see the lines of code behind it.</p>
      <ul>
        {LINES.map(({ name, dash, color, hasArrow }) => (
          <li key={name}>
            <svg width="38" height="12" aria-hidden stroke={color} strokeWidth="1.75" strokeLinecap="round" fill="none">
              <path d="M2 6H34" strokeDasharray={dash} />
              {hasArrow && <path d="M30 2L35 6L30 10" />}
            </svg>
            {name}
          </li>
        ))}
        <li>
          <span className={styles.number}>4</span>
          Number of dependencies behind an arrow
        </li>
      </ul>
    </div>
  );
}

function EntityDetails({ entity, graph, index, dispatch }: Context & { entity: Entity; graph: Graph }) {
  const { id, category, kind, name, file, ownerId } = entity;
  const groups = useMemo(() => relationsOf(index, entity), [index, entity]);
  const members = index.members.get(id) ?? [];
  const variables = index.variables.get(id) ?? [];
  const owner = ownerId === null ? undefined : index.byId.get(ownerId);
  const procedure = kind === 'procedure' ? index.report.procedures.find((item) => item.id === id) : undefined;
  const isShown = graph.shown.objects.some((object) => object.id === id);
  return (
    <>
      <div className={styles.head}>
        <CategoryIcon category={category} size={20} />
        <div>
          <h3>{name}</h3>
          <p>{kindName(entity)}</p>
        </div>
        {!isShown && (
          <button type="button" className={common.button} onClick={() => dispatch({ type: 'show', id })}>
            <Crosshair size={13} /> Show in graph
          </button>
        )}
      </div>
      {/* Every entity of the graph can be the target of an impact analysis. */}
      <div className={styles.action}>
        <AnalyzeButton id={id} dispatch={dispatch} />
      </div>
      <dl className={styles.fields}>
        <Field name="Identifier">{id}</Field>
        {owner && (
          <Field name={kind === 'column' ? 'Table' : 'Belongs to'}>
            <EntityButton entity={owner} dispatch={dispatch} />
          </Field>
        )}
        {kind === 'table' && entity.context !== null && <Field name="Schema">{entity.context}</Field>}
        {procedure?.externalName && <Field name="External name">{procedure.externalName}</Field>}
        {file && (
          <Field name="Source file">
            {file.path}
            <FileStatus file={file} />
          </Field>
        )}
        {procedure?.location && <Field name="Declared in">{lines(procedure.location)}</Field>}
      </dl>
      {category === 'external' && <p className={styles.note}>The code of this {kind} is not in the project, so its own dependencies are unknown.</p>}
      {members.length > 0 && (
        <Section title={kind === 'table' ? 'Columns' : 'Procedures'} count={members.length}>
          <LongList className={styles.members} items={members} render={(member) => <li key={member.id}><EntityButton entity={member} dispatch={dispatch} /></li>} />
        </Section>
      )}
      {groups.map(({ title, relations }) => (
        <Section key={title} title={title} count={relations.length}>
          <LongList items={relations} render={(relation) => <RelationRow key={relation.entity.id} relation={relation} owner={entity} index={index} dispatch={dispatch} />} />
        </Section>
      ))}
      {groups.length === 0 && <p className={styles.note}>No dependencies were found.</p>}
      {variables.length > 0 && (
        <details className={styles.variables}>
          <summary>
            <ChevronRight size={13} aria-hidden /> Variables <span>{variables.length}</span>
          </summary>
          <LongList
            items={variables}
            render={(variable) => (
              <li key={variable.id}>
                <code>{variable.name}</code>
                <small>{[variable.kind.toLowerCase().replace('_', ' '), variable.dataType, lines(variable.location)].filter(Boolean).join(' · ')}</small>
              </li>
            )}
          />
        </details>
      )}
    </>
  );
}

function ConnectionDetails({ selection, view, graph, index, dispatch }: Context & { selection: Extract<Selection, { kind: 'connection' }>; view: View; graph: Graph }) {
  const { mode, types } = view;
  const all = useMemo(() => dependenciesBetween(index, selection.source, selection.target, mode), [index, selection.source, selection.target, mode]);
  const chosen = all.filter(({ type }) => types.has(type));
  const id = connectionId(selection.source, selection.target);
  const isShown = graph.shown.connections.some((connection) => connection.id === id);
  const source = index.byId.get(selection.source);
  const target = index.byId.get(selection.target);
  if (!source || !target) {
    return null;
  }
  return (
    <>
      <div className={styles.connection}>
        <h3>
          <EntityButton entity={source} dispatch={dispatch} />
          <ArrowRight size={14} aria-label="to" />
          <EntityButton entity={target} dispatch={dispatch} />
        </h3>
        <p>{count(chosen.length, 'dependency')}</p>
      </div>
      {!isShown && <p className={styles.note}>The graph does not show this connection now.</p>}
      {all.length > chosen.length && <p className={styles.note}>The filters hide {count(all.length - chosen.length, 'more dependency')} of this connection.</p>}
      <LongList
        items={chosen}
        active={chosen.findIndex((dependency) => dependency.id === selection.dependencyId)}
        render={(dependency) => <Evidence key={dependency.id} dependency={dependency} chosenBy={dependency.id === selection.dependencyId ? selection : null} index={index} />}
      />
    </>
  );
}

function RelationRow({ relation: { entity, dependencies }, owner, index, dispatch }: Context & { relation: Relation; owner: Entity }) {
  // Tells the own code of a program apart from the code of its procedures.
  const procedures = new Set(
    dependencies.flatMap(({ source }) => {
      const code = index.byId.get(source);
      return code?.kind === 'procedure' && code.ownerId !== null && source !== owner.id && source !== entity.id ? [code.name] : [];
    }),
  );
  const isAmbiguous = dependencies.some(({ resolution }) => resolution === 'AMBIGUOUS');
  return (
    <li>
      <details className={styles.relation}>
        <summary>
          <ChevronRight size={13} aria-hidden />
          <EntityButton entity={entity} dispatch={dispatch} />
          {procedures.size > 0 && <small title={`Code of ${[...procedures].join(', ')}`}>in {[...procedures].join(', ')}</small>}
          {isAmbiguous && <CircleHelp size={13} color="var(--warning)" aria-label="Contains ambiguous dependencies" />}
          <span className={styles.count} title={count(dependencies.length, 'dependency')}>
            {dependencies.length}
          </span>
        </summary>
        <LongList items={dependencies} render={(dependency) => <Evidence key={dependency.id} dependency={dependency} chosenBy={null} index={index} />} />
      </details>
    </li>
  );
}

/**
 * One dependency of the report with the place that proves it. It comes into sight
 * whenever a selection chooses it, also if this is the same dependency again.
 */
function Evidence({ dependency, chosenBy, index }: { dependency: Dependency; chosenBy: Selection | null; index: ReportIndex }) {
  const { id, source, target, type, resolution, allColumns, evidence } = dependency;
  const from = index.byId.get(source);
  const to = index.byId.get(target);
  const item = useRef<HTMLLIElement>(null);
  useEffect(() => {
    if (chosenBy) {
      item.current?.scrollIntoView({ block: 'nearest' });
    }
  }, [chosenBy]);
  return (
    <li ref={item} className={styles.evidence} data-active={chosenBy !== null} data-testid={id}>
      <div className={styles.evidenceHead}>
        <strong>{TYPE_NAMES[type]}</strong>
        <code>{to ? fullName(to) : target}</code>
      </div>
      <div className={styles.place}>
        <code>{evidence.file}</code>
        <span>{lines(evidence)}</span>
      </div>
      <div className={styles.tags}>
        <code>{id}</code>
        <span className={resolution === 'EXACT' ? common.badge : common.ambiguous}>{resolution}</span>
        {allColumns && <span className={common.badge}>All columns</span>}
        {from && <small>{from.kind === 'procedure' ? `in ${from.name}` : `in ${from.kind} code`}</small>}
      </div>
    </li>
  );
}

function EntityButton({ entity, dispatch }: { entity: Entity; dispatch: Dispatch<Action> }) {
  return (
    <button type="button" className={styles.entity} title={entity.id} onClick={() => dispatch({ type: 'select', selection: { kind: 'entity', id: entity.id } })}>
      <CategoryIcon category={entity.category} size={13} />
      <span>{entity.name}</span>
    </button>
  );
}

function Section({ title, count: number, children }: { title: string; count: number; children: ReactNode }) {
  return (
    <section className={styles.section} aria-label={title}>
      <h4>
        {title} <span>{number.toLocaleString('en-US')}</span>
      </h4>
      {children}
    </section>
  );
}

function Field({ name, children }: { name: string; children: ReactNode }) {
  return (
    <Fragment>
      <dt>{name}</dt>
      <dd>{children}</dd>
    </Fragment>
  );
}

function FileStatus({ file }: { file: SourceFile }) {
  if (file.status === 'PARSED') {
    return null;
  }
  return <span className={common.ambiguous}>{file.status}</span>;
}

export function lines({ startLine, endLine }: Location): string {
  return startLine === endLine ? `Line ${startLine}` : `Lines ${startLine}–${endLine}`;
}
