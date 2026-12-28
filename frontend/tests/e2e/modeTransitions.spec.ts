// What the user can do while the graph of another mode is arranged.
import { impactThroughColumns } from '../synthetic';
import { Layouts } from './layouts';
import { expect, outside, test, viewport, type ExplorerPage } from './page';

const nodes = (app: ExplorerPage) => app.page.locator('.react-flow__node');
const edges = (app: ExplorerPage) => app.page.locator('.react-flow__edge');
const waiting = (app: ExplorerPage) => app.page.getByText('Arranging the graph');
const title = (app: ExplorerPage) => app.inspector.getByRole('heading', { level: 3 });

/** Both ends of the selected connection and the number of its dependencies. */
async function expectConnection(app: ExplorerPage, source: string, target: string, dependencies: string) {
  await expect(app.inspector).toContainText(source);
  await expect(app.inspector).toContainText(target);
  await expect(app.inspector).toContainText(dependencies);
  await expect(app.inspector).not.toContainText('does not show this connection');
}

let layouts: Layouts;
test.beforeEach(async ({ app, page }) => {
  layouts = new Layouts(page);
  await layouts.install();
  await app.open();
  await layouts.settle();
});

for (const { from, to, arrow, before, after } of [
  { from: 'Overview', to: 'Detailed', arrow: ['CREDITCHK', 'CUSTOMERS'], before: 15, after: 42 },
  { from: 'Detailed', to: 'Overview', arrow: ['LOADLIMIT', 'CREDIT_LIMIT'], before: 42, after: 15 },
] as const) {
  test(`${from} → ${to}: the old graph is gone for the pointer and the keyboard`, async ({ app, page }) => {
    await app.mode(from).click();
    await layouts.settle();
    await expect(nodes(app)).toHaveCount(before);
    await app.explorer.getByRole('button', { name: 'LIMITRPT' }).click();
    await layouts.settle();
    const old = app.edge(arrow[0], arrow[1]);
    const card = (await app.node(arrow[0]).boundingBox())!;
    await old.focus();

    await layouts.hold();
    // Unlike the pointer, this leaves the focus where it is.
    await app.mode(to).evaluate((button) => (button as HTMLElement).click());
    await expect(app.mode(to)).toHaveAttribute('aria-pressed', 'true');
    await expect(nodes(app)).toHaveCount(0);
    await expect(edges(app)).toHaveCount(0);
    await expect(waiting(app)).toBeVisible();
    await page.keyboard.press('Enter');
    await page.mouse.click(card.x + card.width / 2, card.y + card.height / 2);
    await expect(title(app)).toHaveText('LIMITRPT');

    await layouts.release();
    await expect(nodes(app)).toHaveCount(after);
    await expect(waiting(app)).toHaveCount(0);
    await expect(title(app)).toHaveText('LIMITRPT');
    await expect(page.locator('.react-flow__node.selected')).toHaveAttribute('data-id', 'program:LIMITRPT');
  });
}

test('the last of several modes wins', async ({ app }) => {
  await layouts.hold();
  await app.mode('Detailed').click();
  await app.mode('Overview').click();
  await layouts.release();
  await expect(nodes(app)).toHaveCount(15);
  await expect(app.visible).toContainText('15 visible nodes');
  await layouts.hold();
  await app.mode('Detailed').click();
  await app.mode('Overview').click();
  await app.mode('Detailed').click();
  await layouts.release();
  await expect(nodes(app)).toHaveCount(42);
});

test('a failure does not bring the old mode back', async ({ app, page }) => {
  await layouts.hold();
  await app.mode('Detailed').click();
  await layouts.release({ failing: true });
  await expect(page.getByText('The graph could not be arranged: synthetic failure')).toBeVisible();
  await expect(nodes(app)).toHaveCount(0);
  await expect(waiting(app)).toHaveCount(0);
  await app.mode('Overview').click();
  await layouts.settle();
  await expect(page.getByText('could not be arranged')).toHaveCount(0);
  await expect(nodes(app)).toHaveCount(15);
});

test('a selected connection follows the rules of the other mode', async ({ app }) => {
  await app.edge('CREDITCHK', 'CUSTOMERS').focus();
  await app.page.keyboard.press('Enter');
  await expectConnection(app, 'CREDITCHK', 'CUSTOMERS', '4 dependencies');
  await layouts.hold();
  await app.mode('Detailed').click();
  // The inspector does not wait for the graph.
  await expectConnection(app, 'LOADLIMIT', 'CREDIT_LIMIT', '1 dependency');
  await layouts.release();
  await expectConnection(app, 'LOADLIMIT', 'CREDIT_LIMIT', '1 dependency');
  await expect(app.edge('LOADLIMIT', 'CREDIT_LIMIT')).toHaveClass(/selected/);
  await layouts.hold();
  await app.mode('Overview').click();
  await layouts.release();
  await expectConnection(app, 'CREDITCHK', 'CUSTOMERS', '4 dependencies');
  await expect(app.edge('CREDITCHK', 'CUSTOMERS')).toHaveClass(/selected/);
});

test('a selected connection of a large project stays in both modes', async ({ app, page }) => {
  await app.openReport('large.json', { ...impactThroughColumns(200), impact: null });
  await page.getByRole('searchbox').fill('P00150');
  await page.keyboard.press('Enter');
  await layouts.settle();
  await app.edge('P00150', 'T').focus();
  await page.keyboard.press('Enter');
  await expectConnection(app, 'P00150', 'T', '1 dependency');
  for (const [mode, target] of [['Detailed', 'P00150'], ['Overview', 'T']] as const) {
    await layouts.hold();
    await app.mode(mode).click();
    await expect(nodes(app)).toHaveCount(0);
    await layouts.release();
    const selected = page.locator('.react-flow__edge.selected');
    await expect(selected).toHaveAttribute('aria-label', `P00150 to ${target}, 1 dependency`);
    await expectConnection(app, 'P00150', target, '1 dependency');
  }
});

test('a selection does not move the graph that the user arranged', async ({ app, page }) => {
  await page.getByRole('button', { name: 'Zoom out' }).click();
  await layouts.settle();
  const before = await viewport(app);
  await app.node('LIMITRPT').click();
  await app.edge('CREDITCHK', 'CUSTOMERS').focus();
  await page.keyboard.press('Enter');
  await layouts.settle();
  expect(await viewport(app)).toBe(before);
});

test('the source of a selected connection is in sight in the other mode', async ({ app, page }) => {
  // Too high to be shown completely, but not large enough for a neighborhood.
  await app.openReport('high.json', { ...impactThroughColumns(60), impact: null });
  await layouts.settle();
  for (const [mode, name] of [['Detailed', 'P00000'], ['Overview', 'P00059'], ['Detailed', 'P00059']] as const) {
    await page.locator('.react-flow__edge[aria-label^="' + name + ' to "]').focus();
    await page.keyboard.press('Enter');
    await app.mode(mode).click();
    await layouts.settle();
    await expect(page.locator('.react-flow__edge.selected')).toHaveCount(1);
    expect(await outside(app, page.locator(`[data-id="program:${name}"]`)), `${name} in ${mode}`).toBe(0);
  }
});

test('a connection under the pointer does not stay bright without the pointer', async ({ app, page }) => {
  const dimmed = page.locator('.react-flow__node[class*="dimmed"]');
  await app.mode('Detailed').focus();
  await app.edge('CREDITCHK', 'CUSTOMERS').dispatchEvent('mouseover');
  await expect(dimmed).toHaveCount(13);
  await page.keyboard.press('Enter');
  await layouts.settle();
  await app.mode('Overview').focus();
  await page.keyboard.press('Enter');
  await layouts.settle();
  await expect(nodes(app)).toHaveCount(15);
  await expect(dimmed).toHaveCount(0);
});

test('a filter for types keeps the graph and needs no layout', async ({ app, page }) => {
  const [positions, asked] = [await app.positions(), await layouts.asked()];
  await layouts.hold();
  await page.getByRole('region', { name: 'Filters' }).getByLabel('Reads').uncheck();
  await expect(app.visible).toContainText('15 visible nodes');
  await expect(waiting(app)).toHaveCount(0);
  expect(await app.positions()).toEqual(positions);
  expect(await layouts.asked()).toBe(asked);
});

test('the keyboard stays on the button of the mode', async ({ app, page }) => {
  await app.mode('Detailed').focus();
  await page.keyboard.press('Enter');
  await layouts.settle();
  await expect(nodes(app)).toHaveCount(42);
  await expect(app.mode('Detailed')).toBeFocused();
});

test('an object that was searched before does not come into sight again', async ({ app, page }) => {
  await page.getByRole('searchbox').fill('CUSTOMERS');
  await page.keyboard.press('Enter');
  await layouts.settle();
  await app.node('LIMITRPT').click();
  const zoom = () => page.getByLabel('Zoom', { exact: true }).textContent();
  await app.mode('Detailed').click();
  await layouts.settle();
  const fitted = await zoom();
  await page.getByRole('button', { name: 'Fit' }).click();
  expect(await zoom()).toBe(fitted);
});

test('the area without objects still clears the selection', async ({ app, page }) => {
  await app.node('LIMITRPT').click();
  await expect(title(app)).toHaveText('LIMITRPT');
  const filters = page.getByRole('region', { name: 'Filters' });
  for (const kind of ['Programs', 'Tables']) {
    await filters.getByLabel(kind).uncheck();
  }
  await layouts.settle();
  await expect(page.getByText('The filters hide all objects.')).toBeVisible();
  await page.locator('.react-flow__pane').click({ position: { x: 20, y: 20 } });
  await expect(title(app)).toHaveCount(0);
});
