import { Columns3, Database, ExternalLink, Files, SquareFunction, SquareTerminal, type LucideIcon } from 'lucide-react';
import type { Category, Entity, Kind } from '../../model/index';
import type { DependencyType } from '../../model/schema';

export const CATEGORY_ICONS: Record<Category, LucideIcon> = {
  program: SquareTerminal,
  procedure: SquareFunction,
  table: Database,
  column: Columns3,
  copybook: Files,
  external: ExternalLink,
};

export const CATEGORY_NAMES: Record<Category, string> = {
  program: 'Programs',
  procedure: 'Procedures',
  table: 'Tables',
  column: 'Columns',
  copybook: 'Copybooks',
  external: 'External',
};

const KIND_NAMES: Record<Kind, string> = { program: 'Program', procedure: 'Procedure', table: 'Table', column: 'Column', copybook: 'Copybook' };

export function kindName({ kind, category }: Entity): string {
  return category === 'external' ? `External ${KIND_NAMES[kind].toLowerCase()}` : KIND_NAMES[kind];
}

export const TYPE_NAMES: Record<DependencyType, string> = {
  CALLS: 'Calls',
  READS: 'Reads',
  WRITES: 'Writes',
  UPDATES: 'Updates',
  DELETES: 'Deletes',
  REFERENCES: 'References',
  INCLUDES: 'Includes',
};

export function CategoryIcon({ category, size = 15 }: { category: Category; size?: number }) {
  const Icon = CATEGORY_ICONS[category];
  return <Icon size={size} strokeWidth={1.75} color={`var(--${category})`} aria-hidden style={{ flex: 'none' }} />;
}

export function count(number: number, noun: string): string {
  const plural = noun.endsWith('y') ? `${noun.slice(0, -1)}ies` : `${noun}s`;
  return `${number.toLocaleString('en-US')} ${number === 1 ? noun : plural}`;
}
