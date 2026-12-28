import { describe, expect, test } from 'vitest';
import { buildIndex } from '../../src/model/index';
import { relationsOf } from '../../src/model/relations';
import { SCENARIOS } from '../synthetic';
import { DEMO, load, read } from './helpers';

/** Makes every change of the value an error. */
function freeze<T>(value: T): T {
  if (typeof value === 'object' && value !== null && !Object.isFrozen(value)) {
    Object.freeze(value);
    Object.values(value).forEach(freeze);
  }
  return value;
}

describe.each(Object.entries(SCENARIOS))('%s', (_, scenario) => {
  test.each([2, 250, 4000])('with %i dependencies: all of them, in their order', (n) => {
    const { report, entity, expected } = scenario(n);
    const index = buildIndex(freeze(read(report)));
    const groups = relationsOf(index, index.byId.get(entity)!);
    expect(groups.flatMap(({ title, relations }) => relations.map((relation) => [title, relation.entity.id, relation.dependencies.map(({ id }) => id)]))).toEqual(expected);
  });
});

test('neither the report nor the index changes', () => {
  const index = load(DEMO);
  freeze(index.report);
  const listsOf = () => [index.incoming, index.outgoing, index.members].map((map) => [...map].map(([id, list]) => [id, [...list]]));
  const before = listsOf();
  const first = index.entities.map((entity) => relationsOf(index, entity));
  expect(index.entities.map((entity) => relationsOf(index, entity))).toEqual(first);
  expect(listsOf()).toEqual(before);
});
