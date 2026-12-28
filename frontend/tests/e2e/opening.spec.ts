import { readFileSync } from 'node:fs';
import { expect, fixturePath, test, type ExplorerPage } from './page';

// openFile() and loadDemo() wait for the end of the loading. Here reading a file
// is slow, and the page is looked at only once, without waiting. So these tests
// fail if one of them returns too early, or takes another text for the indicator.
const DELAY = 400;

const report = (name: string | null, fixture = '01-basic') => {
  const all = JSON.parse(readFileSync(fixturePath(fixture), 'utf8')) as { project: object };
  return { ...all, project: { ...all.project, name } };
};

const shown = (app: ExplorerPage) =>
  app.page.evaluate(() => {
    const textOf = (selector: string) => document.querySelector(selector)?.textContent ?? null;
    return { title: textOf('[data-testid="project"]'), visible: textOf('[data-testid="visible"]'), alert: textOf('[role="alert"]'), filesRead: document.documentElement.dataset.filesRead };
  });

test.beforeEach(({ app }) =>
  app.page.evaluate((delay) => {
    const read = File.prototype.arrayBuffer;
    let count = 0;
    File.prototype.arrayBuffer = async function (this: File) {
      await new Promise((resolve) => setTimeout(resolve, delay));
      const bytes = await read.call(this);
      document.documentElement.dataset.filesRead = String(++count);
      return bytes;
    };
  }, DELAY),
);

for (const [context, name, file, title] of [
  ['a project named "Loading…"', 'Loading…', 'report.json', 'Loading…'],
  ['a project named "Loading..."', 'Loading...', 'report.json', 'Loading...'],
  ['a file named "Loading…" and a project without a name', null, 'Loading…', 'Loading…'],
  ['a project with another name', 'Control', 'report.json', 'Control'],
] as const) {
  test(`opens ${context}`, async ({ app }) => {
    const before = await shown(app);
    await app.openReport(file, report(name));
    const after = await shown(app);
    expect(after).toMatchObject({ title, alert: null, filesRead: '1' });
    expect(after.visible).not.toBe(before.visible);
  });
}

test('opens the same report again', async ({ app }) => {
  await app.openReport('report.json', report('Loading…'));
  const first = await shown(app);
  await app.page.locator('.react-flow__node').first().click();
  await expect(app.page.locator('.react-flow__node.selected')).toHaveCount(1);
  await app.openReport('report.json', report('Loading…'));
  expect(await shown(app)).toEqual({ ...first, filesRead: '2' });
  expect(await app.page.locator('.react-flow__node.selected').count()).toBe(0);
});

test('opens two reports of projects with the same name', async ({ app }) => {
  await app.openReport('report.json', report('Loading…'));
  const first = await shown(app);
  await app.openReport('report.json', report('Loading…', '11-order-demo'));
  const second = await shown(app);
  expect(second).toMatchObject({ title: 'Loading…', alert: null, filesRead: '2' });
  expect(second.visible).not.toBe(first.visible);
});

test('shows the error of a damaged report, and then a correct report', async ({ app }) => {
  await app.openReport('report.json', report('Loading…'));
  const before = await shown(app);
  await app.openReport('Loading…', '{"project":');
  const failed = await shown(app);
  expect(failed).toMatchObject({ title: 'Loading…', visible: before.visible, filesRead: '2' });
  expect(failed.alert).toContain('Cannot open Loading…. The file is not valid JSON.');
  await app.openReport('report.json', report('Loading…', '11-order-demo'));
  const after = await shown(app);
  expect(after).toMatchObject({ title: 'Loading…', alert: null, filesRead: '3' });
  expect(after.visible).not.toBe(before.visible);
});

test('loads the demo project again', async ({ app, page }) => {
  await page.route('**/demo/*.json', async (route) => {
    await new Promise((resolve) => setTimeout(resolve, DELAY));
    await route.continue();
  });
  await app.mode('Detailed').click();
  await expect(app.mode('Detailed')).toHaveAttribute('aria-pressed', 'true');
  await app.loadDemo();
  expect(await app.mode('Overview').getAttribute('aria-pressed')).toBe('true');
  expect(await shown(app)).toMatchObject({ title: 'Northstar Parts', alert: null });
});
