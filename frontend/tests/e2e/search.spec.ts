import { expect, test, type ExplorerPage } from './page';

/**
 * Types and presses a key in one task, so the page cannot paint in between. A fast
 * user can do the same.
 */
async function typeAndPress(app: ExplorerPage, text: string, key: string) {
  await app.page.getByRole('searchbox').evaluate(
    (element, [value, name]) => {
      const input = element as HTMLInputElement;
      // React notices the change only if its own property is not used.
      Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value')!.set!.call(input, value);
      input.dispatchEvent(new InputEvent('input', { bubbles: true }));
      input.dispatchEvent(new KeyboardEvent('keydown', { key: name!, bubbles: true, cancelable: true }));
    },
    [text, key] as const,
  );
}

/** Finds something like a user who waits for the results. */
async function find(app: ExplorerPage, text: string) {
  await app.page.getByRole('searchbox').fill(text);
  await expect(app.explorer.getByRole('button', { name: text }).first()).toBeVisible();
  await app.page.keyboard.press('Enter');
}

const active = (app: ExplorerPage) => app.inspector.locator('[data-active="true"]');
const heading = (app: ExplorerPage) => app.inspector.getByRole('heading', { level: 3 });

for (const [first, second] of [['dep:7', 'dep:4'], ['dep:16', 'dep:41']] as const) {
  test(`Enter shows ${second} and not ${first} from the query before`, async ({ app }) => {
    await find(app, first);
    await expect(active(app)).toHaveAttribute('data-testid', first);
    await typeAndPress(app, second, 'Enter');
    await expect(active(app)).toHaveAttribute('data-testid', second);
  });
}

test('Enter shows LIMITRPT and not CREDITCHK from the query before', async ({ app }) => {
  await find(app, 'CREDITCHK');
  await expect(heading(app)).toHaveText('CREDITCHK');
  await typeAndPress(app, 'LIMITRPT', 'Enter');
  await expect(heading(app)).toHaveText('LIMITRPT');
});

for (const [first, second] of [['ORDENTRY', 'zzzNotFound'], ['RESERVE', '']] as const) {
  test(`Enter after "${second}" shows nothing from the query ${first}`, async ({ app, page }) => {
    await page.getByRole('searchbox').fill(first);
    await expect(app.explorer.getByRole('button', { name: first })).not.toHaveCount(0);
    await typeAndPress(app, second, 'Enter');
    await expect(second === '' ? app.explorer.getByRole('button', { name: /^Programs/ }) : app.explorer.getByText('Nothing found.')).toBeVisible();
    await expect(app.inspector).toContainText('Select an object');
  });
}

test('Escape clears the current query at once', async ({ app, page }) => {
  await app.node('CREDITCHK').click();
  await typeAndPress(app, 'stock', 'Escape');
  await expect(page.getByRole('searchbox')).toHaveValue('');
  await expect(heading(app)).toHaveText('CREDITCHK');
});

test('typing and Enter without a pause always agree', async ({ app, page }) => {
  for (const id of ['dep:7', 'dep:4', 'dep:16', 'dep:41', 'dep:31', 'dep:62', 'dep:5', 'dep:48']) {
    await page.getByRole('searchbox').press('Control+a');
    await page.keyboard.type(id);
    await page.keyboard.press('Enter');
    await expect(active(app)).toHaveAttribute('data-testid', id);
  }
});
