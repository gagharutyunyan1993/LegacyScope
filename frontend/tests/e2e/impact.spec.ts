import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { impactOf } from '../synthetic';
import { expect, fixturePath, test, type ExplorerPage } from './page';

const LIMIT = 'CUSTOMERS.CREDIT_LIMIT';
const demoPath = (name: string) => new URL(`../../public/demo/${name}.json`, import.meta.url);
const demo = () => JSON.parse(readFileSync(demoPath('northstar-parts'), 'utf8'));

const row = (app: ExplorerPage, name: string) => app.affected.locator('nav').getByRole('button', { name: new RegExp(`^${name} `) });
const target = (app: ExplorerPage) => app.page.getByRole('combobox', { name: 'Change of' });
const steps = (app: ExplorerPage) => app.path.locator('[data-testid^="dep:"]');
const arrow = (app: ExplorerPage, from: string, to: string) => app.edge(from, to);

async function expectNumbers(app: ExplorerPage, numbers: Record<string, number>) {
  await expect(app.summary.locator('dl > div')).toHaveText(Object.entries(numbers).map(([name, number]) => `${name}${number}`));
}

const SIZES = [[1920, 1080], [1440, 900], [1366, 768]] as const;

for (const [width, height] of SIZES) {
  test(`explains the impact of the credit limit from the first click to the evidence at ${width}×${height}`, async ({ app, page }) => {
    await page.setViewportSize({ width, height });
    // 1 to 4: the project, the table, the column and the analysis
    await expect(app.project).toHaveText('Northstar Parts');
    await app.node('CUSTOMERS').click();
    await app.inspector.getByRole('region', { name: 'Columns' }).getByRole('button', { name: 'CREDIT_LIMIT' }).click();
    await app.inspector.getByRole('button', { name: 'Analyze impact' }).click();

    // 5: nine affected entities
    await expect(app.mode('Impact')).toHaveAttribute('aria-pressed', 'true');
    await expect(app.summary.getByRole('heading')).toContainText(LIMIT);
    await expect(app.summary).toContainText('Complete');
    await expectNumbers(app, { 'Affected entities': 9, Direct: 3, Indirect: 6, 'Max depth': 4 });
    await expect(app.affected).toContainText('8 programs · 1 procedure');
    await expect(app.affected.locator('nav').getByRole('button')).toHaveText([/^Direct3/, /^LOADLIMIT/, /^CREDITCHK/, /^LIMITRPT/, /^Distance 22/, /^BOOKORDER/, /^RECHECK/, /^Distance 33/, /^EDI850/, /^NIGHTRUN/, /^ORDENTRY/, /^Distance 41/, /^EDIIMPORT/]);
    await expect(app.visible).toHaveText('10 visible nodes · 8 dependencies · 1 ownership');
    await expect(page.locator('.react-flow__node')).toHaveCount(10);
    await expect(page.locator('.react-flow__edge')).toHaveCount(9);
    await expect(page.locator('.react-flow__edge[aria-label$=", 1 dependency"]')).toHaveCount(8);
    expect(await app.names()).not.toEqual(expect.arrayContaining(['RESERVE']));
    expect(await app.names()).not.toEqual(expect.arrayContaining(['HOLDORDER']));
    await expect(app.node('EDIIMPORT')).toContainText('D4');
    await expect(app.node('EDIIMPORT')).toContainText('Indirect impact');
    await expect(app.node('CREDIT_LIMIT')).toContainText('Target');

    // 6 and 7: four dependencies and one ownership
    const before = await app.positions();
    await row(app, 'EDIIMPORT').click();
    await expect(app.path.getByRole('heading', { name: 'Why is EDIIMPORT affected?' })).toBeVisible();
    await expect(app.path).toContainText('4 dependency steps');
    await expect(app.path).toContainText('dep:4 → dep:16 → dep:31 → dep:41');
    await expect(app.path.getByRole('listitem')).toHaveText([
      /^1LOADLIMIT reads CUSTOMERS\.CREDIT_LIMITCREDITCHK\.sqlrpgle:45–49dep:4EXACT$/,
      /^–CREDITCHK owns LOADLIMITOwnership$/,
      /^2BOOKORDER calls CREDITCHKBOOKORDER\.sqlrpgle:57dep:16EXACT$/,
      /^3EDI850 calls BOOKORDEREDI850\.sqlrpgle:51–52dep:31EXACT$/,
      /^4EDIIMPORT calls EDI850EDIIMPORT\.rpgle:17dep:41EXACT$/,
    ]);
    // The path is bright and all other branches are not. Nothing moves.
    for (const name of ['CREDIT_LIMIT', 'LOADLIMIT', 'CREDITCHK', 'BOOKORDER', 'EDI850', 'EDIIMPORT']) {
      await expect(app.node(name)).not.toHaveClass(/dimmed/);
    }
    for (const name of ['LIMITRPT', 'RECHECK', 'NIGHTRUN', 'ORDENTRY']) {
      await expect(app.node(name)).toHaveClass(/dimmed/);
    }
    await expect(page.locator('.react-flow__edge[class*="bright"]')).toHaveCount(5);
    await expect(arrow(app, 'CREDIT_LIMIT', 'LIMITRPT')).toHaveClass(/dimmed/);
    expect(await app.positions()).toEqual(before);

    // 8 and 9: the other column has another first proof
    await target(app).selectOption('column:CUSTOMERS.CURRENT_BALANCE');
    await expect(app.summary.getByRole('heading')).toContainText('CUSTOMERS.CURRENT_BALANCE');
    await expect(app.path.getByRole('heading', { name: 'Why is EDIIMPORT affected?' })).toBeVisible();
    await expect(app.path).toContainText('dep:5 → dep:16 → dep:31 → dep:41');
    await expect(steps(app).first()).toContainText('LOADLIMIT reads CUSTOMERS.CURRENT_BALANCE');

    // 10: the overview is as it was
    await app.mode('Overview').click();
    await expect(app.visible).toHaveText('15 visible nodes · 16 connections · 2 hidden by filters');
    await expect(app.inspector.getByRole('heading', { name: 'CREDIT_LIMIT' })).toBeVisible();
  });
}

test('begins with the credit limit and keeps both views', async ({ app, page }) => {
  await page.getByRole('region', { name: 'Filters' }).getByLabel('Reads').uncheck();
  await page.getByRole('searchbox').fill('stock');
  await page.keyboard.press('Enter');
  await app.mode('Detailed').click();
  await app.mode('Impact').click();
  await expect(app.summary.getByRole('heading')).toContainText(LIMIT);
  await row(app, 'NIGHTRUN').click();
  await page.getByRole('button', { name: 'Selected path' }).click();

  await app.mode('Detailed').click();
  await expect(app.inspector.getByRole('heading', { name: 'STOCK' })).toBeVisible();
  await expect(page.getByRole('searchbox')).toHaveValue('stock');
  await expect(page.getByRole('region', { name: 'Filters' }).getByLabel('Reads')).not.toBeChecked();
  await app.mode('Impact').click();
  await expect(app.path.getByRole('heading', { name: 'Why is NIGHTRUN affected?' })).toBeVisible();
  await expect(page.getByRole('button', { name: 'Selected path' })).toHaveAttribute('aria-pressed', 'true');
  await expect(app.visible).toContainText('5 visible nodes');
});

test('leads from a step to its connection and back', async ({ app, page }) => {
  await app.mode('Impact').click();
  await row(app, 'EDIIMPORT').click();
  await app.path.getByTestId('dep:16').getByRole('button').click();
  await expect(arrow(app, 'CREDITCHK', 'BOOKORDER')).toHaveClass(/selected/);
  await expect(page.locator('.react-flow__edge.selected')).toHaveCount(1);
  await app.path.getByRole('button', { name: /CREDITCHK owns LOADLIMIT/ }).click();
  await expect(page.locator('.react-flow__edge.selected[class*="ownership"]')).toHaveCount(1);
  await expect(arrow(app, 'CREDITCHK', 'BOOKORDER')).not.toHaveClass(/selected/);

  // A connection of the same path chooses its step, another one its own path.
  await arrow(app, 'BOOKORDER', 'EDI850').focus();
  await page.keyboard.press('Enter');
  await expect(app.path.getByRole('heading', { name: 'Why is EDIIMPORT affected?' })).toBeVisible();
  await expect(app.path.getByTestId('dep:31').getByRole('button')).toHaveAttribute('aria-pressed', 'true');
  await arrow(app, 'RECHECK', 'NIGHTRUN').focus();
  await page.keyboard.press('Enter');
  await expect(app.path.getByRole('heading', { name: 'Why is NIGHTRUN affected?' })).toBeVisible();
  await expect(app.path.getByTestId('dep:56').getByRole('button')).toHaveAttribute('aria-pressed', 'true');

  await app.node('LIMITRPT').click();
  await expect(app.path).toContainText('1 dependency step');
  await expect(row(app, 'LIMITRPT')).toHaveAttribute('aria-current', 'true');
  await page.keyboard.press('Escape');
  await expect(app.path).toContainText('Select an affected entity');
  await expect(page.locator('.react-flow__node[class*="dimmed"]')).toHaveCount(0);
});

test('shows one path and filters distances without changing the result', async ({ app, page }) => {
  await app.mode('Impact').click();
  const onlyPath = page.getByRole('button', { name: 'Selected path' });
  await expect(onlyPath).toBeDisabled();
  await row(app, 'EDIIMPORT').click();
  await onlyPath.click();
  await expect(app.visible).toHaveText('6 visible nodes · 4 dependencies · 1 ownership');
  await page.getByRole('button', { name: 'All paths' }).click();
  await expect(app.visible).toContainText('10 visible nodes');
  await app.path.getByRole('button', { name: 'Clear selection' }).click();

  const level = (name: string) => app.affected.getByRole('group', { name: 'Distances' }).getByRole('button', { name });
  for (const name of ['D1', 'D2', 'D3']) {
    await level(name).click();
  }
  await expect(app.affected.locator('nav').getByRole('button')).toHaveText([/^Distance 41/, /^EDIIMPORT/]);
  await expect(app.affected).toContainText('The filter hides 8 entities.');
  await expectNumbers(app, { 'Affected entities': 9, Direct: 3, Indirect: 6, 'Max depth': 4 });
  // The path of EDIIMPORT needs objects that the filter hides.
  await expect(app.visible).toContainText('6 visible nodes');
  await expect(app.node('BOOKORDER')).toContainText('Hidden, but on the path');
  await expect(app.node('EDIIMPORT')).toContainText('Indirect impact');
  await expect(app.node('LIMITRPT')).toHaveCount(0);
});

test('searches affected entities and folds groups', async ({ app, page }) => {
  await app.mode('Impact').click();
  const search = page.getByRole('searchbox', { name: 'Search affected entities' });
  await search.fill('edi');
  await expect(row(app, 'EDIIMPORT')).toBeVisible();
  await expect(app.affected.locator('nav').getByRole('button')).toHaveText([/^Direct2/, /^LOADLIMIT/, /^CREDITCHK/, /^Distance 31/, /^EDI850/, /^Distance 41/, /^EDIIMPORT/]);
  await search.press('Control+a');
  await page.keyboard.type('nightrun');
  await page.keyboard.press('Enter');
  await expect(app.path.getByRole('heading', { name: 'Why is NIGHTRUN affected?' })).toBeVisible();
  await search.fill('stock');
  await expect(app.affected).toContainText('Nothing found.');
  await search.press('Escape');
  await expect(search).toHaveValue('');
  await expect(app.path.getByRole('heading', { name: 'Why is NIGHTRUN affected?' })).toBeVisible();
  await app.affected.getByRole('button', { name: /^Direct/ }).click();
  await expect(row(app, 'LIMITRPT')).toHaveCount(0);
  await expect(app.affected).toContainText('9');
});

test('shows the owner of a target procedure apart', async ({ app }) => {
  await app.mode('Impact').click();
  await target(app).selectOption('procedure:CREDITCHK.LOADLIMIT');
  await expectNumbers(app, { 'Affected entities': 7, Owner: 1, Direct: 2, Indirect: 4, 'Max depth': 3 });
  await expect(app.affected.locator('nav').getByRole('button').first()).toHaveText(/^Owner1/);
  await expect(app.node('CREDITCHK')).toContainText('D0');
  await row(app, 'CREDITCHK').click();
  await expect(app.path).toContainText('It owns the target, so it has the distance 0.');
  await expect(app.path.getByRole('listitem')).toHaveText([/CREDITCHK owns LOADLIMIT/]);
});

test('analyzes an affected entity and never says that a change is safe', async ({ app, page }) => {
  await app.mode('Impact').click();
  await row(app, 'EDIIMPORT').click();
  await app.path.getByRole('button', { name: 'Analyze impact' }).click();
  await expect(app.summary.getByRole('heading')).toContainText('EDIIMPORT');
  const graph = page.getByRole('region', { name: 'Impact graph' });
  await expect(graph).toContainText('No affected entities found');
  await expect(graph).toContainText('No dependencies on EDIIMPORT were found in the analyzed project.');
  await expect(graph).not.toContainText('may be missing');
  await expect(page.locator('body')).not.toContainText(/\bsafe\b/i);
  await expectNumbers(app, { 'Affected entities': 0, Direct: 0, Indirect: 0, 'Max depth': 0 });
  await expect(app.visible).toHaveText('No affected entities');
});

test('warns about an incomplete result and explains the use of all columns', async ({ app, page }) => {
  await app.openFile(fixturePath('06-native-files-impact'));
  await expect(app.mode('Impact')).toHaveAttribute('aria-pressed', 'true');
  await expect(app.summary.getByRole('heading')).toContainText('CURRATES.NOT_NAMED');
  await expect(app.summary).toContainText('Incomplete');
  await expect(page.getByRole('status').first()).toHaveText(/Impact analysis may be incomplete\. Some dependencies could not be resolved\./);
  await expectNumbers(app, { 'Affected entities': 2, Direct: 2, Indirect: 0, 'Max depth': 1 });
  await expect(app.visible).toHaveText('4 visible nodes · 1 dependency · 2 ownerships');
  await expect(app.node('CURRATES')).toContainText('Used with all columns');
  await app.affected.locator('nav').getByRole('button').nth(1).click();
  await expect(steps(app)).toHaveText([/all columns of CURRATES.*All columns$/]);

  await page.getByRole('button', { name: 'Show issues' }).click();
  const issues = page.getByRole('region', { name: 'Issues' });
  const { diagnostics } = JSON.parse(readFileSync(fixturePath('06-native-files-impact'), 'utf8'));
  const hiding = diagnostics.filter((item: { mayHideDependencies: boolean }) => item.mayHideDependencies);
  await expect(issues.getByRole('listitem')).toHaveCount(hiding.length);
  await expect(issues.getByRole('checkbox')).toBeChecked();
  // A place in the code leads to the graph.
  await issues.getByRole('listitem').first().getByRole('button').click();
  await expect(app.mode('Impact')).toHaveAttribute('aria-pressed', 'false');
  await expect(app.inspector.getByRole('heading', { level: 3 })).toBeVisible();
});

test('says that an empty result can be incomplete', async ({ app, page }) => {
  const report = demo();
  report.impact = { target: 'program:EDIIMPORT', complete: false, items: [] };
  report.diagnostics = [{ id: 'diag:1', severity: 'WARNING', code: 'DYNAMIC_CALL', message: 'x', mayHideDependencies: true, fileId: report.files[0].id, location: null }];
  await app.openReport('impact.json', report);
  await expect(page.getByRole('region', { name: 'Impact graph' })).toContainText('Some dependencies of this project could not be resolved, so affected entities may be missing here.');
  await expect(page.getByText('Impact analysis may be incomplete.')).toBeVisible();
});

test('marks an ambiguous dependency of a complete result', async ({ app, page }) => {
  const report = JSON.parse(readFileSync(fixturePath('10-ambiguous-references'), 'utf8'));
  report.impact = { target: 'column:CUSTOMERS.STATUS', complete: true, items: [{ entityId: 'program:BILLING', distance: 1, path: ['dep:8'] }] };
  await app.openReport('impact.json', report);
  await expect(app.summary).toContainText('Complete');
  await expect(arrow(app, 'STATUS', 'BILLING')).toHaveClass(/ambiguous/);
  await expect(page.locator('.react-flow__edgelabel-renderer button')).toHaveText('?');
  const color = (element: Element) => getComputedStyle(element).stroke;
  expect(await arrow(app, 'STATUS', 'BILLING').locator('.react-flow__edge-path').evaluate(color)).toBe('rgb(210, 153, 34)');
  const head = await arrow(app, 'STATUS', 'BILLING').locator('.react-flow__edge-path').getAttribute('marker-end');
  const marker = page.locator(`marker[id="${head!.replace(/^url\(['"]?#|['"]?\)$/g, '')}"] polyline`);
  expect(await marker.evaluate(color)).toBe('rgb(210, 153, 34)');
  await page.locator('.react-flow__edgelabel-renderer button').click();
  await expect(app.path.getByTestId('dep:8')).toContainText('AMBIGUOUS');
});

test.describe('without a result', () => {
  test.use({ permissions: ['clipboard-read', 'clipboard-write'] });

  test('gives the command for the report of a user, even if it is the demo project', async ({ app, page }) => {
    await app.openFile(fileURLToPath(demoPath('northstar-parts')));
    await expect(app.project).toHaveText('Northstar Parts');
    await app.mode('Impact').click();
    await expect(page.getByText('What do you want to change?')).toBeVisible();
    await app.mode('Overview').click();
    await app.node('CUSTOMERS').click();
    await app.inspector.getByRole('button', { name: 'CREDIT_LIMIT' }).click();
    await app.inspector.getByRole('button', { name: 'Analyze impact' }).click();
    await expect(page.getByRole('heading', { name: `No impact result for ${LIMIT}` })).toBeVisible();
    await expect(page.locator('.react-flow__node')).toHaveCount(0);

    const command = page.getByTestId('command');
    await page.getByRole('button', { name: 'Bash' }).click();
    await page.getByLabel('Project directory').fill(`/srv/it's code`);
    const bash = `legacyscope impact '/srv/it'\\''s code' --name 'Northstar Parts' --target 'column:CUSTOMERS.CREDIT_LIMIT' --output impact.json`;
    await expect(command).toHaveText(bash);
    await page.getByRole('button', { name: 'Copy' }).click();
    await expect(page.getByRole('button', { name: 'Copied' })).toBeVisible();
    expect(await page.evaluate(() => navigator.clipboard.readText())).toBe(bash);
    await page.getByRole('button', { name: 'PowerShell' }).click();
    await expect(command).toHaveText(`.\\legacyscope.exe impact '/srv/it''s code' --name 'Northstar Parts' --target 'column:CUSTOMERS.CREDIT_LIMIT' --output impact.json`);
    await expect(page.getByText('PowerShell 7.3')).toHaveCount(0);
    await page.getByLabel('Project directory').fill('a "b"');
    await expect(page.getByText('PowerShell 7.3')).toBeVisible();
  });

  test('leads back to the only result of a report', async ({ app, page }) => {
    await app.openFile(fixturePath('northstar-impact'));
    await expectNumbers(app, { 'Affected entities': 9, Direct: 3, Indirect: 6, 'Max depth': 4 });
    await expect(target(app)).toHaveCount(0);
    await row(app, 'BOOKORDER').click();
    await app.path.getByRole('button', { name: 'Analyze impact' }).click();
    await expect(page.getByRole('heading', { name: 'No impact result for BOOKORDER' })).toBeVisible();
    await page.getByRole('button', { name: `Show ${LIMIT}` }).click();
    await expect(app.visible).toContainText('10 visible nodes');
  });
});

for (const [name, change, message] of [
  ['belong to another report', (text: string) => text.replace(/"crc32":"\w+"/, '"crc32":"00000000"'), 'The impact results belong to another report.'],
  ['are damaged', (text: string) => text.slice(0, 500), 'The file is not valid JSON.'],
  ['are missing', () => null, 'is not available (404)'],
] as const) {
  test(`the demo project works if its results ${name}`, async ({ app, page }) => {
    await page.route('**/demo/northstar-impact.json', (route) => {
      const body = change(readFileSync(demoPath('northstar-impact'), 'utf8'));
      return body === null ? route.fulfill({ status: 404 }) : route.fulfill({ body, contentType: 'application/json' });
    });
    page.removeAllListeners('console'); // the browser reports the missing file
    await page.getByRole('button', { name: 'Load demo' }).click();
    await expect(app.node('CUSTOMERS')).toBeVisible();
    await app.mode('Impact').click();
    await expect(page.getByText('The stored results of the demo project cannot be used.')).toContainText(message);
    await expect(page.getByRole('heading', { name: `No impact result for ${LIMIT}` })).toBeVisible();
    await app.mode('Overview').click();
    await expect(app.visible).toContainText('15 visible nodes');
  });
}

test('sends nothing during an impact analysis', async ({ app, page }) => {
  const requests: string[] = [];
  page.on('request', (request) => requests.push(request.url()));
  await app.openFile(fixturePath('northstar-impact'));
  await row(app, 'EDIIMPORT').click();
  await app.path.getByRole('button', { name: 'Analyze impact' }).click();
  await page.getByLabel('Project directory').fill('secret');
  await expect(page.getByTestId('command')).toContainText('secret');
  expect(requests.filter((url) => !url.endsWith('.woff2'))).toEqual([]);
});

test('begins with the target if the graph is larger than its area', async ({ app, page }) => {
  await app.openReport('impact.json', impactOf(1, 40));
  await expect(app.visible).toContainText('41 visible nodes');
  await expect(app.node('T')).toBeInViewport({ ratio: 1 });
  await expect(app.node('C00000S00000')).toBeVisible();
  await expect(page.locator('.react-flow__node').last()).not.toBeInViewport();
});

test('shows a part of a very long path and lists all of it', async ({ app, page }) => {
  await app.openReport('impact.json', impactOf(400, 1));
  await expectNumbers(app, { 'Affected entities': 400, Direct: 1, Indirect: 399, 'Max depth': 400 });
  await expect(page.locator('.react-flow__node')).toHaveCount(25);
  await expect(page.getByRole('status').filter({ hasText: 'too large' })).toContainText('24 of 400 affected entities');
  await page.getByRole('searchbox').fill('S00399');
  await page.keyboard.press('Enter');
  await expect(app.node('C00000S00399')).toBeInViewport();
  await expect(page.getByRole('status').filter({ hasText: 'too large' })).toContainText('24 of 400 steps');
  await expect(app.path).toContainText('400 dependency steps');
  await expect(page.locator('.react-flow__node')).toHaveCount(25);
  await app.path.getByTestId('dep:1').getByRole('button').click();
  await expect(app.node('T')).toBeInViewport();
  await expect(arrow(app, 'T', 'C00000S00000')).toHaveClass(/selected/);
  await app.path.getByRole('button', { name: /^Show more/ }).click();
  await expect(steps(app)).toHaveCount(400);
});

for (const [width, height] of SIZES) {
  test(`the impact fits into ${width}×${height}`, async ({ app, page }) => {
    await page.setViewportSize({ width, height });
    await app.mode('Impact').click();
    await expect(app.node('EDIIMPORT')).toBeVisible();
    await row(app, 'EDIIMPORT').click();
    expect(await page.evaluate(() => [document.documentElement.scrollWidth, document.documentElement.scrollHeight])).toEqual([width, height]);
    for (const part of [app.summary, app.affected, app.path, page.getByRole('contentinfo'), page.getByRole('button', { name: 'Reset' }), target(app), ...(await steps(app).all())]) {
      await expect(part).toBeInViewport({ ratio: 1 });
    }
    const canvas = (await page.locator('.react-flow').boundingBox())!;
    for (const node of await page.locator('.react-flow__node').all()) {
      const box = (await node.boundingBox())!;
      expect(box.x).toBeGreaterThan(canvas.x);
      expect(box.y).toBeGreaterThan(canvas.y);
      expect(box.x + box.width).toBeLessThan(canvas.x + canvas.width);
      expect(box.y + box.height).toBeLessThan(canvas.y + canvas.height);
    }
    // Names stay readable.
    expect(parseInt((await page.getByLabel('Zoom', { exact: true }).textContent())!)).toBeGreaterThanOrEqual(75);
  });
}
