// What the graph shows while a change of the filters is arranged: only what the
// new filters allow, as far as it already has a place.
import { DEPENDENCY_TYPES } from '../../src/model/schema';
import { TYPE_NAMES } from '../../src/components/common/kinds';
import { reportOf, type Uses } from '../synthetic';
import { Layouts } from './layouts';
import { expect, test, type ExplorerPage } from './page';

interface Picture {
  readonly nodes: readonly string[];
  /** The name of every connection contains the number of its dependencies. */
  readonly edges: ReadonlyMap<string, string>;
}

const filter = (app: ExplorerPage, name: string) => app.page.getByRole('region', { name: 'Filters' }).getByLabel(name);
const waiting = (app: ExplorerPage) => app.page.getByText('Arranging the graph');

/**
 * What the user sees. React Flow measures new objects in the next frame and only
 * then draws their connections, so the page is read after that frame is painted.
 */
async function picture(app: ExplorerPage): Promise<Picture> {
  const [nodes, edges] = await app.page.evaluate(async () => {
    await new Promise((resolve) => requestAnimationFrame(() => setTimeout(resolve)));
    const read = (kind: string) => [...document.querySelectorAll(`.react-flow__${kind}`)].map((element): [string, string] => [element.getAttribute('data-id')!, element.getAttribute('aria-label')!]);
    return [read('node'), read('edge')] as const;
  });
  return { nodes: nodes.map(([id]) => id).sort(), edges: new Map(edges.sort(([a], [b]) => (a < b ? -1 : 1))) };
}

/** The part of the new picture whose objects were already in the old one. */
function shared(before: Picture, after: Picture): Picture {
  const nodes = after.nodes.filter((id) => before.nodes.includes(id));
  const isShared = (id: string) => (id.startsWith('[') ? (JSON.parse(id) as string[]).every((end) => nodes.includes(end)) : nodes.includes(id.replace('owns ', '')));
  return { nodes, edges: new Map([...after.edges].filter(([id]) => isShared(id))) };
}

let layouts: Layouts;
test.beforeEach(async ({ app, page }) => {
  layouts = new Layouts(page);
  await layouts.install();
  await app.open();
  await layouts.settle();
});

/** Carries out a change of the filters and compares the pictures of all moments. */
async function expectTransition(app: ExplorerPage, change: () => Promise<void>, context?: string) {
  const before = await picture(app);
  await layouts.hold();
  await change();
  const meanwhile = await picture(app);
  await layouts.release();
  const after = await picture(app);
  expect(meanwhile, context).toEqual(shared(before, after));
  expect(meanwhile.nodes.length, context).toBeGreaterThan(0);
  return { before, meanwhile, after };
}

for (const mode of ['Overview', 'Detailed'] as const) {
  for (const type of DEPENDENCY_TYPES) {
    test(`${mode}: ${type} stays hidden while copybooks come and go`, async ({ app }) => {
      await app.mode(mode).click();
      await filter(app, 'Copybooks').setChecked(false);
      await filter(app, TYPE_NAMES[type]).uncheck();
      await layouts.settle();
      const shown = await expectTransition(app, () => filter(app, 'Copybooks').check(), 'on');
      expect(shown.after.nodes.length).toBeGreaterThan(shown.before.nodes.length);
      const hidden = await expectTransition(app, () => filter(app, 'Copybooks').uncheck(), 'off');
      expect(hidden.after).toEqual(shown.before);
    });
  }
}

test('a hidden connection cannot be selected during the layout', async ({ app, page }) => {
  await filter(app, 'Reads').uncheck();
  await filter(app, 'References').uncheck();
  await expect(app.edge('CREDITCHK', 'CUSTOMERS')).toHaveCount(0);
  await expectTransition(app, async () => {
    await filter(app, 'Copybooks').check();
    await expect(app.edge('CREDITCHK', 'CUSTOMERS')).toHaveCount(0);
    // A connection that is visible has its dependencies in the inspector.
    await app.edge('ORDENTRY', 'BOOKORDER').focus();
    await page.keyboard.press('Enter');
    await expect(app.inspector).toContainText('BOOKORDER');
    await expect(app.inspector.getByText(/^[1-9]\d* dependenc/)).toBeVisible();
    await expect(app.inspector).not.toContainText('does not show this connection');
  });
  await expect(app.edge('CREDITCHK', 'CUSTOMERS')).toHaveCount(0);
  await expect(app.edge('ORDENTRY', 'BOOKORDER')).toHaveClass(/selected/);
});

test('objects of a category that was switched off are gone at once', async ({ app }) => {
  await layouts.hold();
  await filter(app, 'Tables').uncheck();
  await expect(app.node('CUSTOMERS')).toHaveCount(0);
  await expect(app.edge('CREDITCHK', 'CUSTOMERS')).toHaveCount(0);
  await expect(app.node('CREDITCHK')).toBeVisible();
  await layouts.release();
  await expect(app.node('CUSTOMERS')).toHaveCount(0);
});

test('a filter for types works at once during the layout', async ({ app }) => {
  await expectTransition(app, async () => {
    await filter(app, 'Copybooks').check();
    await expect(app.edge('CREDITCHK', 'CUSTOMERS')).toHaveAttribute('aria-label', /, 4 dependencies$/);
    await filter(app, 'Reads').uncheck();
    await expect(app.edge('CREDITCHK', 'CUSTOMERS')).toHaveAttribute('aria-label', /, 1 dependency$/);
    await filter(app, 'References').uncheck();
    await expect(app.edge('CREDITCHK', 'CUSTOMERS')).toHaveCount(0);
    await filter(app, 'Reads').check();
    await expect(app.edge('CREDITCHK', 'CUSTOMERS')).toHaveAttribute('aria-label', /, 3 dependencies$/);
  });
});

test('the last of several quick changes wins', async ({ app }) => {
  await filter(app, 'Reads').uncheck();
  await expectTransition(app, async () => {
    for (const name of ['Copybooks', 'Tables', 'Copybooks', 'Tables', 'Copybooks']) {
      await filter(app, name).click();
    }
  });
  await expect(filter(app, 'Copybooks')).toBeChecked();
  await expect(app.node('CUSTOMERS')).toBeVisible();
});

test('a selected connection keeps its evidence', async ({ app, page }) => {
  await filter(app, 'References').uncheck();
  await app.edge('CREDITCHK', 'CUSTOMERS').focus();
  await page.keyboard.press('Enter');
  const evidence = await app.inspector.innerText();
  expect(evidence).toContain('3 dependencies');
  await expectTransition(app, async () => {
    await filter(app, 'Copybooks').check();
    await expect(app.edge('CREDITCHK', 'CUSTOMERS')).toHaveClass(/selected/);
    expect(await app.inspector.innerText()).toBe(evidence);
  });
  await expect(app.edge('CREDITCHK', 'CUSTOMERS')).toHaveClass(/selected/);
  expect(await app.inspector.innerText()).toBe(evidence);
});

test('a failure after a change of the categories leaves no graph', async ({ app, page }) => {
  await filter(app, 'Reads').uncheck();
  await layouts.hold();
  await filter(app, 'Copybooks').check();
  await layouts.release({ failing: true });
  await expect(page.getByText('The graph could not be arranged: synthetic failure')).toBeVisible();
  expect(await picture(app)).toEqual({ nodes: [], edges: new Map() });
  await layouts.hold();
  await filter(app, 'Copybooks').uncheck();
  await expect(waiting(app)).toBeVisible();
  await layouts.release();
  await expect(app.visible).toContainText('15 visible nodes');
  await expect(app.node('CREDITCHK')).toBeVisible();
  await expect(app.edge('CREDITCHK', 'CUSTOMERS')).toHaveAttribute('aria-label', /, 1 dependency$/);
});

test('the neighborhood in a large project follows the filters at once', async ({ app, page }) => {
  // The first 100 programs read the table and call the next program.
  const names = Array.from({ length: 200 }, (_, i) => `P${String(i).padStart(5, '0')}`);
  const uses = names.slice(0, 100).flatMap((name, i): Uses[] => [
    { source: `program:${name}`, target: 'table:T', type: 'READS', times: 2 },
    { source: `program:${name}`, target: `program:${names[i + 1]}`, type: 'CALLS', times: 1 },
  ]);
  await app.openReport('large.json', reportOf(names, uses));
  await expect(app.node('T')).toBeVisible(); // the first layout of this report has begun and ended
  await layouts.settle();
  await expect(app.visible).toContainText('25 visible nodes');
  const off = await expectTransition(app, async () => {
    await filter(app, 'Calls').uncheck();
    await expect(app.edge('P00000', 'P00001')).toHaveCount(0);
  });
  expect(off.meanwhile.nodes.length).toBeLessThanOrEqual(25);
  await expectTransition(app, async () => {
    await filter(app, 'Copybooks').click();
    await expect(app.edge('P00000', 'P00001')).toHaveCount(0);
    await expect(app.edge('P00000', 'T')).toHaveAttribute('aria-label', /, 2 dependencies$/);
  });

  // Another center: nothing of the first neighborhood has a place in the second one.
  await layouts.hold();
  await page.getByRole('searchbox').fill('P00150');
  await page.keyboard.press('Enter');
  await expect(app.node('P00000')).toHaveCount(0);
  await expect(waiting(app)).toBeVisible();
  await layouts.release();
  expect((await picture(app)).nodes).toEqual(['program:P00150']);
});
