import { readFileSync } from 'node:fs';
import { expect, fixturePath, test } from './page';

const demo = () => JSON.parse(readFileSync(new URL('../../public/demo/northstar-parts.json', import.meta.url), 'utf8'));

test('opens with the project Northstar Parts', async ({ app, page }) => {
  await expect(app.project).toHaveText('Northstar Parts');
  for (const text of ['10 Programs', '5 Procedures', '5 Tables', '78 Dependencies', '0 Issues']) {
    await expect(page.getByText(text, { exact: true })).toBeVisible();
  }
  await expect(app.visible).toHaveText('15 visible nodes · 16 connections · 2 hidden by filters');
  await expect(page.locator('.react-flow__node')).toHaveCount(15);
  await expect(page.locator('.react-flow__edge')).toHaveCount(16);
});

test('finds CREDITCHK', async ({ app, page }) => {
  await page.getByRole('searchbox').fill('creditchk');
  await app.explorer.getByRole('button', { name: 'CREDITCHK Program' }).click();
  await expect(app.inspector.getByRole('heading', { name: 'CREDITCHK' })).toBeVisible();
  await expect(app.inspector.getByRole('definition').filter({ hasText: 'CREDITCHK.sqlrpgle' })).toBeVisible();
  const section = (name: string) => app.inspector.getByRole('region', { name, exact: true });
  await expect(section('Called by').getByRole('button')).toHaveText(['BOOKORDER', 'RECHECK']);
  await expect(section('Procedures').getByRole('button')).toHaveText(['LOADLIMIT']);
  await expect(section('Tables used').getByRole('button')).toHaveText(['CUSTOMERS']);
  await expect(section('Tables used')).toContainText('in LOADLIMIT');
  await expect(section('Includes').getByRole('button')).toHaveText(['orders.rpgleinc']);
  await expect(app.node('CREDITCHK')).toHaveClass(/selected/);
});

test('selects CUSTOMERS without moving anything', async ({ app, page }) => {
  const before = await app.positions();
  await app.node('CUSTOMERS').click();
  const section = (name: string) => app.inspector.getByRole('region', { name, exact: true });
  await expect(section('Columns').getByRole('button')).toHaveText(['CREDIT_LIMIT', 'CURRENT_BALANCE', 'ID', 'NAME']);
  await expect(section('Used by').getByRole('button')).toHaveText(['CREDITCHK', 'LIMITRPT']);
  // Neighbors stay bright, everything else is dimmed.
  await expect(app.node('CREDITCHK')).not.toHaveClass(/dimmed/);
  await expect(app.node('LIMITRPT')).not.toHaveClass(/dimmed/);
  await expect(app.node('STOCK')).toHaveClass(/dimmed/);
  expect(await app.positions()).toEqual(before);

  await page.keyboard.press('Escape');
  await expect(app.node('STOCK')).not.toHaveClass(/dimmed/);
  await expect(app.inspector).toContainText('Select an object');
});

test('shows the evidence of the four dependencies between CREDITCHK and CUSTOMERS', async ({ app, page }) => {
  await app.edge('CREDITCHK', 'CUSTOMERS').focus();
  await page.keyboard.press('Enter');
  await expect(app.inspector.getByText('4 dependencies', { exact: true })).toBeVisible();
  await expect(app.inspector.getByRole('listitem')).toHaveCount(4);
  const evidence = app.inspector.getByTestId('dep:4');
  for (const text of ['Reads', 'CUSTOMERS.CREDIT_LIMIT', 'CREDITCHK.sqlrpgle', 'Lines 45–49', 'dep:4', 'EXACT', 'in LOADLIMIT']) {
    await expect(evidence).toContainText(text);
  }
});

test('opens a connection with the pointer, on its number and on its line', async ({ app, page }) => {
  const labels = page.locator('.react-flow__edgelabel-renderer button');
  await expect(labels).toHaveCount(8);
  const four = labels.filter({ hasText: /^4$/ });
  await four.click();
  await expect(app.inspector.getByText('4 dependencies', { exact: true })).toBeVisible();
  // The highlighted line does not cover the number.
  const layerOf = (selector: string) => page.locator(selector).evaluate((element) => Number(getComputedStyle(element).zIndex));
  expect(await layerOf('.react-flow__edgelabel-renderer')).toBeGreaterThan(await layerOf('.react-flow__edges svg:has(.react-flow__edge.selected)'));

  await page.keyboard.press('Escape');
  const point = await app.edge('NIGHTRUN', 'RECHECK').locator('.react-flow__edge-path').evaluate((path: SVGPathElement) => {
    const middle = path.getPointAtLength(path.getTotalLength() / 2);
    const matrix = path.getScreenCTM()!;
    return { x: matrix.a * middle.x + matrix.e, y: matrix.d * middle.y + matrix.f };
  });
  await page.mouse.move(point.x, point.y);
  await expect(app.edge('NIGHTRUN', 'RECHECK')).toHaveClass(/bright/);
  await expect(app.node('NIGHTRUN')).not.toHaveClass(/dimmed/);
  await expect(app.node('STOCK')).toHaveClass(/dimmed/);
  await page.mouse.click(point.x, point.y);
  await expect(app.inspector.getByText('1 dependency', { exact: true })).toBeVisible();
});

test('finds a dependency by its identifier', async ({ app, page }) => {
  await page.getByRole('searchbox').fill('DEP:4');
  await app.explorer.getByRole('button', { name: 'dep:4 CREDITCHK.LOADLIMIT reads CUSTOMERS.CREDIT_LIMIT' }).click();
  await expect(app.inspector.getByTestId('dep:4')).toHaveAttribute('data-active', 'true');
});

test('switches to the detailed view and shows copybooks', async ({ app, page }) => {
  await expect(page.getByLabel('Procedures', { exact: true })).toBeDisabled();
  await page.getByRole('button', { name: 'Detailed' }).click();
  await expect(app.visible).toHaveText('42 visible nodes · 62 connections · 2 hidden by filters');
  await expect(page.locator('.react-flow__node')).toHaveCount(42);
  // The lines between owners and their parts are no connections.
  await expect(page.locator('.react-flow__edge')).toHaveCount(62 + 27);

  await page.getByLabel('Copybooks').check();
  await expect(app.visible).toHaveText('44 visible nodes · 71 connections');
  await expect(page.locator('.react-flow__node')).toHaveCount(44);

  await page.getByRole('button', { name: 'Overview' }).click();
  await expect(app.visible).toHaveText('17 visible nodes · 25 connections');
});

test('shows a hidden object from the search', async ({ app, page }) => {
  await page.getByRole('searchbox').fill('customers.credit');
  await page.keyboard.press('Enter');
  await expect(page.getByRole('button', { name: 'Detailed' })).toHaveAttribute('aria-pressed', 'true');
  await expect(app.node('CREDIT_LIMIT')).toBeInViewport();
  await expect(app.node('CREDIT_LIMIT')).toHaveClass(/selected/);
  await expect(app.inspector.getByRole('heading', { name: 'CREDIT_LIMIT' })).toBeVisible();
});

test('filters types of dependencies before it groups them', async ({ app, page }) => {
  const before = await app.positions();
  for (const type of ['Calls', 'Reads', 'Writes', 'Deletes', 'References', 'Includes']) {
    await page.getByRole('region', { name: 'Filters' }).getByLabel(type).uncheck();
  }
  await expect(app.visible).toContainText('15 visible nodes · 3 connections');
  await page.getByRole('region', { name: 'Filters' }).getByLabel('Reads').check();
  await app.edge('CREDITCHK', 'CUSTOMERS').focus();
  await page.keyboard.press('Enter');
  await expect(app.inspector.getByText('3 dependencies', { exact: true })).toBeVisible();
  await expect(app.inspector).toContainText('The filters hide 1 more dependency of this connection.');
  expect(await app.positions()).toEqual(before);
});

test('keeps a visible dependency in the other mode', async ({ app, page }) => {
  await page.getByRole('region', { name: 'Filters' }).getByLabel('Reads').uncheck();
  await app.edge('CREDITCHK', 'CUSTOMERS').focus();
  await page.keyboard.press('Enter');
  await expect(app.inspector.getByTestId('dep:7')).toBeVisible();
  await page.getByRole('button', { name: 'Detailed' }).click();
  await expect(app.inspector.getByRole('heading', { level: 3 })).toHaveText(/LOADLIMIT.*ID/);
  await expect(app.inspector.getByText('1 dependency', { exact: true })).toBeVisible();
  await expect(app.inspector.getByTestId('dep:7')).toBeVisible();
  await expect(app.inspector).not.toContainText('The graph does not show this connection now.');
  await expect(app.edge('LOADLIMIT', 'ID')).toHaveClass(/selected/);
  await page.getByRole('button', { name: 'Overview' }).click();
  await expect(app.edge('CREDITCHK', 'CUSTOMERS')).toHaveClass(/selected/);
  await expect(app.inspector.getByTestId('dep:7')).toBeVisible();
});

test('explains a selected connection that the filters hide', async ({ app, page }) => {
  await app.edge('CREDITCHK', 'CUSTOMERS').focus();
  await page.keyboard.press('Enter');
  await page.getByRole('region', { name: 'Filters' }).getByLabel('Tables').uncheck();
  await expect(app.node('CUSTOMERS')).toHaveCount(0);
  await expect(app.inspector.getByText('4 dependencies', { exact: true })).toBeVisible();
  await expect(app.inspector).toContainText('The graph does not show this connection now.');
});

test('moves an object, puts it back and zooms', async ({ app, page }) => {
  const before = await app.positions();
  const box = (await app.node('STOCK').boundingBox())!;
  await page.mouse.move(box.x + 20, box.y + 10);
  await page.mouse.down();
  await page.mouse.move(box.x + 60, box.y + 70, { steps: 5 });
  await page.mouse.up();
  const after = await app.positions();
  expect(after['table:STOCK']).not.toBe(before['table:STOCK']);
  expect({ ...after, 'table:STOCK': '' }).toEqual({ ...before, 'table:STOCK': '' });
  await page.getByRole('button', { name: 'Reset' }).click();
  expect(await app.positions()).toEqual(before);

  const zoom = page.getByLabel('Zoom', { exact: true });
  const fitted = await zoom.textContent();
  await page.getByRole('button', { name: 'Zoom in' }).click();
  await expect(zoom).not.toHaveText(fitted!);
  await page.getByRole('button', { name: 'Fit' }).click();
  await expect(zoom).toHaveText(fitted!);
});

test('keeps the graph in sight if its area changes', async ({ app, page }) => {
  const canvas = page.locator('.react-flow');
  const zoom = page.getByLabel('Zoom', { exact: true });
  const fitted = await zoom.textContent();
  const isInside = async () => {
    const area = (await canvas.boundingBox())!;
    const boxes = await Promise.all((await page.locator('.react-flow__node').all()).map((node) => node.boundingBox()));
    return boxes.every((box) => box!.x > area.x && box!.y > area.y && box!.x + box!.width < area.x + area.width && box!.y + box!.height < area.y + area.height);
  };
  await page.setViewportSize({ width: 1440, height: 560 });
  await expect.poll(isInside).toBe(true);
  await page.setViewportSize({ width: 1440, height: 900 });
  await expect(zoom).toHaveText(fitted!);
  await page.getByRole('button', { name: '0 Issues' }).click();
  await expect.poll(isInside).toBe(true);

  // After the user changed the view, only its center stays.
  await page.getByRole('button', { name: 'Zoom in' }).click();
  await expect(zoom).not.toHaveText(fitted!);
  const chosen = await zoom.textContent();
  const distance = async () => {
    const [area, node] = [(await canvas.boundingBox())!, (await app.node('EDI_STAGE').boundingBox())!];
    return Math.round(node.x - (area.x + area.width / 2));
  };
  const before = await distance();
  await page.getByRole('button', { name: 'Hide explorer' }).click();
  await expect.poll(async () => Math.abs((await distance()) - before)).toBeLessThanOrEqual(1);
  await expect(zoom).toHaveText(chosen!);
});

test('hides and shows the panels', async ({ app, page }) => {
  await page.getByRole('button', { name: 'Hide explorer' }).click();
  await page.getByRole('button', { name: 'Hide inspector' }).click();
  await expect(app.explorer).toHaveCount(0);
  await expect(app.inspector).toHaveCount(0);
  await page.getByRole('button', { name: 'Show explorer' }).click();
  await page.getByRole('button', { name: 'Show inspector' }).click();
  await expect(app.explorer).toBeVisible();
  await expect(app.inspector).toBeVisible();
});

test('opens another report and then the demo again', async ({ app, page }) => {
  await app.node('CUSTOMERS').click();
  await app.openFile(fixturePath('11-order-demo'));
  await expect(app.project).toHaveText('11-order-demo.json');
  await expect(app.inspector).toContainText('Select an object');
  await expect(app.node('INVOICE')).toBeVisible();
  await expect(app.node('INVOICE')).toContainText('External program');
  await page.getByRole('button', { name: 'Load demo' }).click();
  await expect(app.project).toHaveText('Northstar Parts');
});

test('explores a report with an impact analysis', async ({ app }) => {
  await app.openFile(fixturePath('northstar-impact'));
  await expect(app.mode('Impact')).toHaveAttribute('aria-pressed', 'true');
  await app.mode('Overview').click();
  await expect(app.visible).toHaveText('15 visible nodes · 16 connections · 2 hidden by filters');
});

test('opens a dropped file', async ({ app, page }) => {
  const content = readFileSync(fixturePath('03-program-calls'), 'utf8');
  const data = await page.evaluateHandle((text) => {
    const transfer = new DataTransfer();
    transfer.items.add(new File([text], 'dropped.json', { type: 'application/json' }));
    return transfer;
  }, content);
  await page.dispatchEvent('main', 'dragover', { dataTransfer: data });
  await expect(page.getByText('Drop a JSON report to open it')).toBeVisible();
  await page.dispatchEvent('main', 'drop', { dataTransfer: data });
  await expect(app.project).toHaveText('dropped.json');
  await expect(page.getByText('Drop a JSON report to open it')).toHaveCount(0);
});

test('keeps the project if a report is damaged', async ({ app, page }) => {
  await app.node('CREDITCHK').click();
  const alert = page.getByRole('alert');

  await app.openReport('cut.json', JSON.stringify(demo()).slice(0, 2000));
  await expect(alert).toContainText('Cannot open cut.json. The file is not valid JSON.');
  await expect(alert).toContainText('The current project stays open.');

  const report = demo();
  report.dependencies[3].target = 'column:NONE.X';
  await app.openReport('wrong.json', report);
  await expect(alert).toContainText('The target column:NONE.X of dep:4 is not in the report.');

  await expect(app.project).toHaveText('Northstar Parts');
  await expect(app.inspector.getByRole('heading', { name: 'CREDITCHK' })).toBeVisible();
  await expect(app.visible).toContainText('15 visible nodes · 16 connections');
  await page.getByRole('button', { name: 'Dismiss' }).click();
  await expect(alert).toHaveCount(0);

  // The same file can be chosen again after it was corrected.
  await app.openReport('wrong.json', demo());
  await expect(alert).toHaveCount(0);
});

test('shows diagnostics and warns about missing dependencies', async ({ app, page }) => {
  await page.getByRole('button', { name: '0 Issues' }).click();
  await expect(page.getByText('The analyzer found no issues in this project.')).toBeVisible();
  await expect(page.getByText('Some dependencies may be missing.')).toHaveCount(0);

  await app.openFile(fixturePath('09-unsupported-syntax'));
  await expect(page.getByText('Some dependencies may be missing.')).toBeVisible();
  await page.getByRole('button', { name: 'Show issues' }).click();
  const issues = page.getByRole('region', { name: 'Issues' });
  const report = JSON.parse(readFileSync(fixturePath('09-unsupported-syntax'), 'utf8'));
  await expect(issues.getByRole('listitem')).toHaveCount(report.diagnostics.length);
  const [first] = report.diagnostics;
  const item = issues.getByTestId(first.id);
  await expect(item).toContainText(first.code);
  await expect(item).toContainText(first.message);
  await expect(item).toContainText(first.fileId.replace('file:', ''));

  const errors = report.diagnostics.filter((d: { severity: string }) => d.severity === 'ERROR').length;
  await issues.getByRole('button', { name: /^Warning/ }).click();
  await issues.getByRole('button', { name: /^Info/ }).click();
  expect(errors).toBeGreaterThan(0);
  await expect(issues.getByRole('listitem')).toHaveCount(errors);

  // Issues that hide nothing are no reason for the warning.
  await app.openFile(fixturePath('10-ambiguous-references'));
  await expect(page.getByRole('button', { name: '5 Issues' })).toBeVisible();
  await expect(page.getByText('Some dependencies may be missing.')).toHaveCount(0);
});

test('marks ambiguous connections, uses of all columns and recursion', async ({ app, page }) => {
  await app.openFile(fixturePath('10-ambiguous-references'));
  await expect(page.locator('.react-flow__edge[class*="ambiguous"]').first()).toBeAttached();
  await page.locator('.react-flow__edgelabel-renderer button[data-ambiguous="true"]').first().click();
  await expect(app.inspector.getByText('AMBIGUOUS').first()).toBeVisible();

  await app.openFile(fixturePath('06-native-files'));
  await expect(app.project).toHaveText('06-native-files.json');
  // The graph of the other report disappears at once, before the new one is ready.
  await expect(page.locator('.react-flow__edge[class*="ambiguous"]')).toHaveCount(0);
  await page.locator('.react-flow__edge[aria-label]').first().focus();
  await page.keyboard.press('Enter');
  await expect(app.inspector.getByText('All columns').first()).toBeVisible();

  await app.openFile(fixturePath('08-circular-dependencies'));
  await expect(app.project).toHaveText('08-circular-dependencies.json');
  await expect(app.edge('REORDER', 'REORDER')).toHaveCount(0);
  await page.getByRole('button', { name: 'Detailed' }).click();
  await expect(app.edge('ORDERPARTS', 'ORDERPARTS')).toBeAttached();
});

for (const [width, height] of [[1920, 1080], [1440, 900], [1366, 768]] as const) {
  test(`fits into ${width}×${height}`, async ({ app, page }) => {
    await page.setViewportSize({ width, height });
    await page.getByRole('button', { name: 'Fit' }).click();
    await app.node('CREDITCHK').click();
    // The page itself never scrolls, and every part of it is in sight.
    expect(await page.evaluate(() => [document.documentElement.scrollWidth, document.documentElement.scrollHeight])).toEqual([width, height]);
    for (const part of [page.getByRole('banner'), app.explorer, app.inspector, page.getByRole('region', { name: 'Filters' }), page.getByRole('contentinfo'), page.getByRole('button', { name: 'Reset' })]) {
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
    expect(canvas.width).toBeGreaterThan(width * 0.55);
  });
}
