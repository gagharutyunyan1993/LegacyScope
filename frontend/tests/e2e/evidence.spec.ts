import { manySelects } from '../synthetic';
import { expect, test, type ExplorerPage } from './page';

const filter = (app: ExplorerPage, name: string) => app.page.getByRole('region', { name: 'Filters' }).getByLabel(name);

async function find(app: ExplorerPage, id: string) {
  await app.page.getByRole('searchbox').fill(id);
  await app.page.keyboard.press('Enter');
}

async function expectEvidence(app: ExplorerPage, id: string) {
  const item = app.inspector.getByTestId(id);
  await expect(item).toHaveAttribute('data-active', 'true');
  await expect(item).toBeInViewport({ ratio: 1 });
  await expect(app.inspector.locator('[data-active="true"]')).toHaveCount(1);
}

/** The numbers of the dependencies that the inspector lists. */
const listed = (app: ExplorerPage) => app.inspector.locator('[data-testid^="dep:"]').evaluateAll((items) => items.map((item) => Number(item.getAttribute('data-testid')!.slice(4))));

test('shows the evidence of a found dependency anywhere in a long list', async ({ app }) => {
  await app.openReport('big.json', manySelects(2500));
  await expect(app.node('BIG')).toBeVisible();
  for (const position of [1, 99, 100, 101, 240, 600, 601, 5000, 1]) {
    await find(app, `dep:${position}`);
    await expectEvidence(app, `dep:${position}`);
    const numbers = await listed(app);
    // A part of the list in its order, without gaps, and not all of it.
    expect(numbers).toEqual(numbers.map((_, i) => numbers[0]! + i));
    expect(numbers.length).toBeLessThanOrEqual(1000);
  }
});

test('reaches the whole list from the evidence', async ({ app }) => {
  await app.openReport('big.json', manySelects(400));
  await expect(app.node('BIG')).toBeVisible();
  await find(app, 'dep:240');
  await expectEvidence(app, 'dep:240');
  await app.inspector.getByRole('button', { name: /^Show previous/ }).click();
  await app.inspector.getByRole('button', { name: /^Show more/ }).click();
  await expect(app.inspector.getByRole('button', { name: /^Show / })).toHaveCount(0);
  expect(await listed(app)).toEqual(Array.from({ length: 800 }, (_, i) => i + 1));
});

test('shows the evidence again, also after changes of the page', async ({ app, page }) => {
  await app.openReport('big.json', manySelects(150));
  await expect(app.node('BIG')).toBeVisible();
  await find(app, 'dep:290');
  await expectEvidence(app, 'dep:290');

  // The user looked at something else in the list.
  await app.inspector.getByTestId('dep:201').scrollIntoViewIfNeeded();
  await expect(app.inspector.getByTestId('dep:290')).not.toBeInViewport();
  await find(app, 'dep:290');
  await expectEvidence(app, 'dep:290');

  // Filters move it to another place and back.
  await filter(app, 'Reads').uncheck();
  await expect(app.inspector.getByText('0 dependencies', { exact: true })).toBeVisible();
  await filter(app, 'Reads').check();
  await expectEvidence(app, 'dep:290');

  // In the detailed mode, it is the 140th of another connection.
  await page.getByRole('button', { name: 'Detailed' }).click();
  await expect(app.inspector.getByText('150 dependencies', { exact: true })).toBeVisible();
  await expectEvidence(app, 'dep:290');

  // A hidden inspector would hide the evidence.
  await page.getByRole('button', { name: 'Hide inspector' }).click();
  await find(app, 'dep:3');
  await expectEvidence(app, 'dep:3');
});
