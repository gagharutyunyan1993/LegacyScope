// The graph shows a long path in parts. Whatever step the user selects, its end
// must be in sight after the last layout, also if the part before contained it.
import { impactOf } from '../synthetic';
import { Layouts } from './layouts';
import { expect, test, type ExplorerPage } from './page';

const LENGTH = 400;
const nameOf = (step: number) => (step === 0 ? 'T' : `C00000S${String(step - 1).padStart(5, '0')}`);
const stepOf = (app: ExplorerPage, step: number) => app.path.getByTestId(`dep:${step}`).getByRole('button');
const viewport = (app: ExplorerPage) => app.page.locator('.react-flow__viewport').evaluate((element) => (element as HTMLElement).style.transform);

/** How far an object is outside of the graph, in pixels; 0 if all of it is visible. */
async function outside(app: ExplorerPage, name: string): Promise<number> {
  const area = (await app.page.locator('.react-flow').boundingBox())!;
  const box = await app.node(name).boundingBox();
  return box ? Math.max(0, area.x - box.x, area.y - box.y, box.x + box.width - area.x - area.width, box.y + box.height - area.y - area.height) : Infinity;
}

/** Everything that must be true for a selected step after its layout. */
async function expectStep(app: ExplorerPage, step: number, context: string) {
  expect(await outside(app, nameOf(step)), `${context}: step ${step} is outside`).toBe(0);
  const selected = app.page.locator('.react-flow__edge.selected');
  await expect(selected, context).toHaveCount(1);
  await expect(selected, context).toHaveAttribute('aria-label', new RegExp(`^${nameOf(step - 1)} to ${nameOf(step)},`));
  await expect(app.path.locator('button[aria-pressed="true"]'), context).toHaveCount(1);
  await expect(stepOf(app, step), context).toHaveAttribute('aria-pressed', 'true');
  await expect(app.path.getByRole('heading', { name: `Why is ${nameOf(LENGTH)} affected?` }), context).toBeVisible();
  expect(await app.page.locator('.react-flow__node').count(), context).toBeLessThanOrEqual(25);
}

/** Selects the last program, with all of its 400 steps in the list. */
async function open(app: ExplorerPage, paths: 'All paths' | 'Selected path'): Promise<Layouts> {
  const layouts = new Layouts(app.page);
  await layouts.install();
  await app.open();
  await app.openReport('impact.json', impactOf(LENGTH, 1));
  await app.page.getByRole('searchbox').fill('S00399');
  await app.page.keyboard.press('Enter');
  await app.page.getByRole('button', { name: paths }).click();
  await app.path.getByRole('button', { name: /^Show more/ }).click();
  await expect(stepOf(app, LENGTH)).toBeVisible();
  await layouts.settle();
  return layouts;
}

const SEQUENCES = [
  [400, 380, 1, 384, 400],
  [1, 24, 25, 24, 1],
  [399, 400, 399],
  [400, 380, 381, 382],
];

for (const paths of ['All paths', 'Selected path'] as const) {
  for (const isDelayed of [false, true]) {
    for (const sequence of SEQUENCES) {
      test(`${paths}${isDelayed ? ', slow layout' : ''}: ${sequence.join(' → ')}`, async ({ app }) => {
        const layouts = await open(app, paths);
        for (const [position, step] of sequence.entries()) {
          if (isDelayed) {
            await layouts.hold();
          }
          await stepOf(app, step).click();
          await (isDelayed ? layouts.release() : layouts.settle());
          await expectStep(app, step, sequence.slice(0, position + 1).join(' → '));
        }
      });
    }
  }

  test(`${paths}: the last of several quick steps wins`, async ({ app }) => {
    const layouts = await open(app, paths);
    for (const quick of [[400, 380, 1, 384], [1, 400, 380], [380, 400, 200, 1]]) {
      await layouts.hold();
      for (const step of quick) {
        await stepOf(app, step).click();
      }
      await layouts.release();
      await expectStep(app, quick.at(-1)!, quick.join(' → '));
    }
  });
}

test('another kind of paths keeps the selected step in sight', async ({ app, page }) => {
  const layouts = await open(app, 'All paths');
  await stepOf(app, 400).click();
  await layouts.settle();
  for (const paths of ['Selected path', 'All paths']) {
    await page.getByRole('button', { name: paths }).click();
    await layouts.settle();
    await expectStep(app, 400, paths);
  }
});

test('nothing but a new step or layout moves the graph again', async ({ app, page }) => {
  const layouts = await open(app, 'Selected path');
  await stepOf(app, 380).click();
  await layouts.settle();
  const area = (await page.locator('.react-flow').boundingBox())!;
  const [x, y] = [area.x + 40, area.y + 400];
  await page.mouse.move(x, y);
  await page.mouse.down();
  await page.mouse.move(x + 30, y - 380, { steps: 5 });
  await page.mouse.up();
  await page.getByRole('button', { name: 'Zoom out' }).click();
  await layouts.settle();
  expect(await outside(app, nameOf(380))).toBeGreaterThan(0);
  const [moved, asked] = [await viewport(app), await layouts.asked()];

  // All of this draws the page again.
  await page.getByRole('searchbox').fill('S003');
  await page.getByRole('searchbox').fill('');
  await app.affected.getByRole('button', { name: /^Distance 400/ }).click();
  await page.locator('.react-flow__edge').nth(3).dispatchEvent('mouseover');
  await layouts.settle();
  expect([await viewport(app), await layouts.asked()]).toEqual([moved, asked]);

  // The same step is a new wish to see it.
  await stepOf(app, 380).click();
  await layouts.settle();
  await expectStep(app, 380, 'again');
});
