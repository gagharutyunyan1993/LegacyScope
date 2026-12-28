import { fileURLToPath } from 'node:url';
import { expect, test } from './page';

// A project with 1,002 files and 5,000 dependencies. "npm run test:large" creates
// the report with the generator of the integration tests.
const REPORT = fileURLToPath(new URL('../generated/mass-dependency.json', import.meta.url));

/** Limits in milliseconds, about five times the usual values. */
const LIMITS: Record<string, number> = { load: 1000, projection: 250, layout: 3000, render: 1000 };

test('explores a large project', async ({ app, page }) => {
  await page.evaluate(() => {
    performance.clearMeasures();
    const pauses: number[] = [];
    Object.assign(window, { pauses });
    new PerformanceObserver((list) => pauses.push(...list.getEntries().map(({ duration }) => duration))).observe({ entryTypes: ['longtask'] });
  });
  const start = Date.now();
  await app.openFile(REPORT);
  await expect(app.project).toHaveText('Mass Dependency');
  await expect(page.getByText('This graph is too large to read.')).toBeVisible();
  await expect(app.node('APP0000')).toBeVisible();
  const total = Date.now() - start;
  await expect.poll(() => page.evaluate(() => performance.getEntriesByName('legacyscope:render').length)).toBe(1);

  const { times, pauses } = await page.evaluate(() => ({
    times: Object.fromEntries(performance.getEntriesByType('measure').map(({ name, duration }) => [name.replace('legacyscope:', ''), Math.round(duration)])),
    pauses: (window as unknown as { pauses: number[] }).pauses,
  }));
  console.log(`From the file to the picture: ${total} ms`, times, `longest pause: ${Math.round(Math.max(0, ...pauses))} ms`);
  for (const [step, limit] of Object.entries(LIMITS)) {
    expect(times[step], step).toBeLessThan(limit);
  }
  expect(Math.max(0, ...pauses)).toBeLessThan(1000);

  // Nothing is lost, and the page says what it leaves out.
  await expect(page.getByText('5,000 Dependencies', { exact: true })).toBeVisible();
  await expect(app.visible).toHaveText('25 visible nodes · 24 connections · 978 hidden');
  // Names stay readable.
  expect(parseInt((await page.getByLabel('Zoom', { exact: true }).textContent())!)).toBeGreaterThanOrEqual(50);

  // The last program is far outside of the first view.
  await expect(app.node('APP0999')).toHaveCount(0);
  await page.getByRole('searchbox').fill('app0999');
  await page.keyboard.press('Enter');
  await expect(app.node('APP0999')).toHaveClass(/selected/);
  await expect(app.visible).toContainText('3 visible nodes · 2 connections');
  await app.edge('APP0999', 'ORDERS').focus();
  await page.keyboard.press('Enter');
  await expect(app.inspector.getByText('3 dependencies', { exact: true })).toBeVisible();

  await app.node('ORDERS').click();
  await expect(app.inspector.getByRole('region', { name: 'Used by' })).toContainText('1,000');
  await expect(app.inspector.getByRole('button', { name: 'Show more (900 items left)' })).toBeVisible();
  await page.getByRole('region', { name: 'Filters' }).getByLabel('Reads').uncheck();
  await expect(app.visible).toContainText('visible nodes');
  await expect(page.getByText('5,000 Dependencies', { exact: true })).toBeVisible();
});
