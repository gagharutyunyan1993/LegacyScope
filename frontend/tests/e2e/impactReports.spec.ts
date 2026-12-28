// Compares what the page shows with the results that the command line wrote.
import { readdirSync, readFileSync } from 'node:fs';
import { expect, test, type ExplorerPage } from './page';

interface Item {
  entityId: string;
  distance: number;
  path: string[];
}
interface Result {
  target: string;
  complete: boolean;
  items: Item[];
}
interface Dependency {
  id: string;
  resolution: string;
  evidence: { file: string; startLine: number; endLine: number };
}

const read = (path: string) => JSON.parse(readFileSync(new URL(`../../${path}`, import.meta.url), 'utf8'));
const SAMPLES = readdirSync(new URL('../impacts', import.meta.url));

/** Chooses every affected entity and compares all numbers, paths and places. */
async function compare(app: ExplorerPage, { target, complete, items }: Result, dependencies: readonly Dependency[]) {
  const { page } = app;
  const atDistance = (matches: (distance: number) => boolean) => items.filter(({ distance }) => matches(distance)).length;
  const owners = atDistance((distance) => distance === 0);
  const numbers = [items.length, ...(owners > 0 ? [owners] : []), atDistance((distance) => distance === 1), atDistance((distance) => distance > 1), Math.max(0, ...items.map(({ distance }) => distance))];
  await expect(app.summary.locator('h2 [title]').first(), target).toHaveAttribute('title', target);
  expect(await app.summary.locator('dd').allTextContents(), target).toEqual(numbers.map(String));
  await expect(app.summary).toContainText(complete ? 'Complete' : 'Incomplete');
  if (items.length === 0) {
    await expect(page.getByRole('heading', { name: 'No affected entities found' })).toBeVisible();
    return;
  }
  const used = new Set(items.flatMap(({ path }) => path)).size;
  await expect(app.visible, target).toContainText(` · ${used} ${used === 1 ? 'dependency' : 'dependencies'} · `);

  const byId = new Map(dependencies.map((dependency) => [dependency.id, dependency]));
  const placeOf = ({ file, startLine, endLine }: Dependency['evidence']) => `${file}:${startLine}${endLine === startLine ? '' : `–${endLine}`}`;
  const expected = new Map(items.map(({ entityId, path }) => [entityId, path.map((id) => [id, placeOf(byId.get(id)!.evidence), byId.get(id)!.resolution])]));
  const rows = app.affected.locator('nav li li button');
  await expect(rows).toHaveCount(items.length);
  const shown = new Map<string, unknown>();
  for (let i = 0; i < items.length; i++) {
    await rows.nth(i).click();
    await expect(rows.nth(i)).toHaveAttribute('aria-current', 'true');
    const selected = page.locator('.react-flow__node.selected');
    await expect(selected).toHaveCount(1);
    const steps = await app.path.locator('[data-testid^="dep:"]').evaluateAll((all) =>
      all.map((step) => {
        const [place, id] = step.querySelectorAll('code');
        return [id?.textContent, place?.textContent, id?.nextElementSibling?.textContent];
      }),
    );
    shown.set((await selected.getAttribute('data-id'))!, steps);
  }
  expect(shown, target).toEqual(expected);
}

const PARTS = 4;
for (let part = 0; part < PARTS; part++) {
  test(`shows all results of the demo project, part ${part + 1}`, async ({ app, page }) => {
    const { dependencies } = read('public/demo/northstar-parts.json');
    const { results }: { results: Result[] } = read('public/demo/northstar-impact.json');
    expect(results).toHaveLength(44);
    await app.mode('Impact').click();
    for (const result of results.filter((_, i) => i % PARTS === part)) {
      await page.getByRole('combobox', { name: 'Change of' }).selectOption(result.target);
      await compare(app, result, dependencies);
    }
  });
}

test('the samples have 127 results', () => {
  expect(SAMPLES.flatMap((name) => read(`tests/impacts/${name}`).results)).toHaveLength(127);
});

for (const name of SAMPLES) {
  test(`shows all results of the sample ${name}`, async ({ app }) => {
    const report = read(`tests/fixtures/${name}`);
    for (const result of read(`tests/impacts/${name}`).results as Result[]) {
      await app.openReport(name, { ...report, impact: result });
      await compare(app, result, report.dependencies);
    }
  });
}
