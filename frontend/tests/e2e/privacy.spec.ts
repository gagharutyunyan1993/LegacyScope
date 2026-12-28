import { test as plain } from '@playwright/test';
import { readFileSync } from 'node:fs';
import { expect, fixturePath, test } from './page';

// The fixture `app` makes sure that the page only sends requests of the type GET
// to its own server, in every test.

test('sends and stores nothing of a report', async ({ app, page, context }) => {
  const requests: string[] = [];
  await app.node('CUSTOMERS').click();
  page.on('request', (request) => requests.push(request.url()));
  await app.openFile(fixturePath('05-embedded-sql'));
  await expect(app.project).toHaveText('05-embedded-sql.json');
  await page.getByRole('button', { name: 'Detailed' }).click();
  await page.getByRole('searchbox').fill('orders');
  await page.keyboard.press('Enter');
  await expect(app.inspector.getByRole('heading')).toContainText(['Inspector', 'ORDERS']);
  // Only fonts of the page itself can be loaded late.
  expect(requests.filter((url) => !url.endsWith('.woff2'))).toEqual([]);

  const stored = await page.evaluate(async () => [localStorage.length, sessionStorage.length, (await indexedDB.databases()).length, (await caches.keys()).length]);
  expect(stored).toEqual([0, 0, 0, 0]);
  expect(await context.cookies()).toEqual([]);
});

test('forbids requests to other servers', async ({ app, page }) => {
  await expect(app.project).toBeVisible();
  const policy = (await page.locator('meta[http-equiv="Content-Security-Policy"]').getAttribute('content'))!;
  expect(policy.split('; ')).toEqual(expect.arrayContaining(["default-src 'none'", "script-src 'self'", "connect-src 'self'"]));
  expect(policy).not.toMatch(/http|\*|unsafe-eval/);
});

// Without the fixture, which does not allow the attempt.
plain('the browser enforces the policy', async ({ page }) => {
  await page.goto('/');
  const violations = await page.evaluate(async () => {
    const found: string[] = [];
    document.addEventListener('securitypolicyviolation', ({ effectiveDirective }) => found.push(effectiveDirective));
    await fetch('https://legacyscope.invalid/', { method: 'POST', body: 'report' }).catch(() => undefined);
    const script = document.createElement('script');
    script.textContent = 'document.title = "changed"';
    document.body.append(script);
    await new Promise((resolve) => setTimeout(resolve, 100));
    return found;
  });
  expect(violations).toEqual(['connect-src', 'script-src-elem']);
  await expect(page).toHaveTitle('LegacyScope');
});

test('shows names, messages and paths as text', async ({ app, page }) => {
  const report = JSON.parse(readFileSync(fixturePath('11-order-demo'), 'utf8'));
  const markup = '<img src=x onerror="document.title=1"><script>document.title=1</script>';
  const link = 'javascript:document.title=1//https://legacyscope.invalid';
  report.project.name = markup;
  report.programs[0].name = markup;
  report.diagnostics[0].message = markup;
  const file = report.files.find((item: { id: string }) => item.id === report.diagnostics[0].fileId);
  const replace = JSON.stringify(report).replaceAll(`"file":"${file.path}"`, `"file":${JSON.stringify(link)}`).replaceAll(`"path":"${file.path}"`, `"path":${JSON.stringify(link)}`);
  await app.openReport('markup.json', replace);
  await expect(app.project).toHaveText(markup);
  await page.getByRole('button', { name: /Issue/ }).first().click();
  await expect(page.getByRole('region', { name: 'Issues' })).toContainText(markup);
  await expect(page.getByRole('region', { name: 'Issues' })).toContainText(link);
  await page.locator('.react-flow__node').first().click();
  await expect(app.inspector).toContainText('Identifier');

  await expect(page).toHaveTitle('LegacyScope');
  await expect(page.locator('img, iframe, #root script')).toHaveCount(0);
  // The only link of the page belongs to React Flow.
  expect(await page.locator('a').evaluateAll((links) => links.map((item) => item.getAttribute('href')))).toEqual([expect.stringMatching(/^https:\/\/reactflow\.dev/)]);
});
