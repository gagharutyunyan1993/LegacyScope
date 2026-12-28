// What the user can do while a new graph is being arranged, and how the choice
// and the kind of paths fit together. The answers of the layout worker wait until
// a test lets them go, so no test depends on the speed of the computer.
import type { Page } from '@playwright/test';
import { impactOf } from '../synthetic';
import { expect, fixturePath, test, type ExplorerPage } from './page';

const LIMIT = 'column:CUSTOMERS.CREDIT_LIMIT';
const BALANCE = 'column:CUSTOMERS.CURRENT_BALANCE';
const STOCK = 'column:STOCK.AVAILABLE';

interface Gate {
  held: boolean;
  waiting: (() => void)[];
  failing: boolean;
}
type GatedWindow = Window & typeof globalThis & { layouts: Gate };

/** Controls when the page receives an answer of the layout worker. */
class Layouts {
  constructor(private readonly page: Page) {}

  async install() {
    await this.page.addInitScript(() => {
      const gate: Gate = { held: false, waiting: [], failing: false };
      (window as unknown as GatedWindow).layouts = gate;
      window.Worker = class extends Worker {
        override set onmessage(receive: (answer: { data: unknown }) => void) {
          super.onmessage = ({ data }: MessageEvent) => {
            const answer = () => receive({ data: gate.failing ? { id: data.id, error: new Error('synthetic failure') } : data });
            if (gate.held) {
              gate.waiting.push(answer);
            } else {
              answer();
            }
          };
        }
      };
    });
  }

  hold() {
    return this.page.evaluate(() => void ((window as unknown as GatedWindow).layouts.held = true));
  }

  /** Lets the given number of layouts and all later ones go. */
  async release(expected: number, { failing = false } = {}) {
    await this.page.waitForFunction((count) => (window as unknown as GatedWindow).layouts.waiting.length === count, expected);
    await this.page.evaluate((isFailing) => {
      const gate = (window as unknown as GatedWindow).layouts;
      gate.held = false;
      gate.failing = isFailing;
      gate.waiting.splice(0).forEach((answer) => answer());
    }, failing);
  }

  succeed() {
    return this.page.evaluate(() => void ((window as unknown as GatedWindow).layouts.failing = false));
  }
}

const row = (app: ExplorerPage, name: string) => app.affected.locator('nav').getByRole('button', { name: new RegExp(`^${name} `) });
const nodes = (app: ExplorerPage) => app.page.locator('.react-flow__node');
const change = (app: ExplorerPage, target: string) => app.page.getByRole('combobox', { name: 'Change of' }).selectOption(target);
const allPaths = (app: ExplorerPage) => app.page.getByRole('button', { name: 'All paths' });
const onlyPath = (app: ExplorerPage) => app.page.getByRole('button', { name: 'Selected path' });
const why = (app: ExplorerPage, name: string) => app.path.getByRole('heading', { name: `Why is ${name} affected?` });

async function expectNothingChosen(app: ExplorerPage) {
  await expect(app.path).toContainText('Select an affected entity');
  await expect(app.page.locator('.react-flow__node.selected')).toHaveCount(0);
  await expectAllPaths(app);
  await expect(onlyPath(app)).toBeDisabled();
}

async function expectAllPaths(app: ExplorerPage) {
  await expect(allPaths(app)).toHaveAttribute('aria-pressed', 'true');
  await expect(onlyPath(app)).toHaveAttribute('aria-pressed', 'false');
}

test.describe('while the graph of another target is arranged', () => {
  let layouts: Layouts;
  test.beforeEach(async ({ app, page }) => {
    layouts = new Layouts(page);
    await layouts.install();
    await app.open();
    await app.mode('Impact').click();
    await expect(nodes(app)).toHaveCount(10);
  });

  test('the old one is gone', async ({ app }) => {
    await layouts.hold();
    await change(app, STOCK);
    await expect(app.summary.getByRole('heading')).toContainText('STOCK.AVAILABLE');
    await expect(nodes(app)).toHaveCount(0);
    await expect(app.page.getByText('Arranging the graph')).toBeVisible();
    await layouts.release(1);
    await expect(nodes(app)).toHaveCount(6);
    await expect(app.page.getByText('Arranging the graph')).toHaveCount(0);
    await expect(app.node('LIMITRPT')).toHaveCount(0);
    await expectNothingChosen(app);
  });

  test('a choice that is not affected ends', async ({ app }) => {
    await row(app, 'LIMITRPT').click();
    await onlyPath(app).click();
    await expect(nodes(app)).toHaveCount(2);
    await layouts.hold();
    await change(app, STOCK);
    await expectNothingChosen(app);
    await layouts.release(1);
    await expect(nodes(app)).toHaveCount(6);
    await expectNothingChosen(app);
  });

  test('a choice that is affected stays with its new path', async ({ app }) => {
    await row(app, 'EDIIMPORT').click();
    await expect(app.path).toContainText('dep:4 → dep:16 → dep:31 → dep:41');
    await layouts.hold();
    await change(app, BALANCE);
    // The evidence does not wait for the graph.
    await expect(app.path).toContainText('dep:5 → dep:16 → dep:31 → dep:41');
    await expect(nodes(app)).toHaveCount(0);
    await layouts.release(1);
    await expect(nodes(app)).toHaveCount(10);
    await expect(app.page.locator('.react-flow__node.selected')).toHaveAttribute('data-id', 'program:EDIIMPORT');
    await expect(why(app, 'EDIIMPORT')).toBeVisible();
  });

  test('an empty result needs no graph, and the way back works', async ({ app }) => {
    await layouts.hold();
    await change(app, 'program:EDIIMPORT');
    await expect(app.page.getByRole('heading', { name: 'No affected entities found' })).toBeVisible();
    await expect(nodes(app)).toHaveCount(0);
    await change(app, LIMIT);
    await expect(app.page.getByRole('heading', { name: 'No affected entities found' })).toHaveCount(0);
    // The last finished graph belongs to this target, so it needs no new layout.
    await expect(nodes(app)).toHaveCount(10);
    await layouts.release(2);
    await expect(nodes(app)).toHaveCount(10);
    await expect(app.visible).toHaveText('10 visible nodes · 8 dependencies · 1 ownership');
  });

  test('the last of several targets wins', async ({ app }) => {
    await layouts.hold();
    await change(app, 'program:CREDITCHK');
    await change(app, STOCK);
    await layouts.release(2);
    await expect(nodes(app)).toHaveCount(6);
    await expect(app.node('AVAILABLE')).toContainText('Target');
    await expect(app.summary.getByRole('heading')).toContainText('STOCK.AVAILABLE');
  });

  test('a failure does not bring the old one back', async ({ app }) => {
    await layouts.hold();
    await change(app, STOCK);
    await layouts.release(1, { failing: true });
    await expect(app.page.getByText('The graph could not be arranged: synthetic failure')).toBeVisible();
    await expect(nodes(app)).toHaveCount(0);
    await expect(app.page.getByText('Arranging the graph')).toHaveCount(0);
    // The list and the evidence do not need the graph.
    await row(app, 'EDIIMPORT').click();
    await expect(why(app, 'EDIIMPORT')).toBeVisible();
    // The message belongs to one graph and not to the next one.
    await layouts.succeed();
    await layouts.hold();
    await change(app, BALANCE);
    await expect(app.page.getByText('could not be arranged')).toHaveCount(0);
    await layouts.release(1);
    await expect(nodes(app)).toHaveCount(10);
  });

  test('a failure for the same target hides the graph that does not fit any more', async ({ app }) => {
    await row(app, 'EDIIMPORT').click();
    await layouts.hold();
    await onlyPath(app).click();
    await layouts.release(1, { failing: true });
    await expect(app.page.getByText('could not be arranged')).toBeVisible();
    await expect(nodes(app)).toHaveCount(0);
    // The next try begins without the old message.
    await layouts.succeed();
    await layouts.hold();
    await allPaths(app).click();
    await expect(app.page.getByText('could not be arranged')).toHaveCount(0);
    await expect(app.page.getByText('Arranging the graph')).toBeVisible();
    await layouts.release(1);
    await expect(nodes(app)).toHaveCount(10);
  });

  test('a click on an object that a filter has just hidden chooses nothing wrong', async ({ app }) => {
    await change(app, 'table:CUSTOMERS');
    await expect(nodes(app)).toHaveCount(11);
    await layouts.hold();
    for (const name of ['D1', 'D2', 'D3', 'D4']) {
      await app.affected.getByRole('button', { name, exact: true }).click();
    }
    await app.node('CREDIT_LIMIT').click();
    await expectNothingChosen(app);
  });
});

// The target, an affected entity and an object that its path leads through.
for (const [target, entity, between, { paths, all }] of [
  ['table:CUSTOMERS', 'EDIIMPORT', 'CREDIT_LIMIT', { paths: 7, all: 11 }],
  ['column:CURRATES.NOT_NAMED', 'REGIONLD', 'CURRATES', { paths: 4, all: 4 }],
] as const) {
  test(`an object between ${target} and ${entity} ends the single path`, async ({ app, page }) => {
    await app.mode('Impact').click();
    if (target === 'table:CUSTOMERS') {
      await change(app, target);
    } else {
      await app.openFile(fixturePath('06-native-files-impact'));
    }
    await expect(nodes(app)).toHaveCount(all);
    await row(app, entity).click();
    await onlyPath(app).click();
    await expect(nodes(app)).toHaveCount(paths);

    await app.node(between).click();
    await expect(app.path.getByRole('heading', { name: between })).toBeVisible();
    await expect(nodes(app)).toHaveCount(all);
    await expectAllPaths(app);
    await expect(onlyPath(app)).toBeDisabled();

    // An affected entity keeps the kind of paths, the target ends it.
    await row(app, entity).click();
    await expectAllPaths(app);
    await onlyPath(app).click();
    await expect(onlyPath(app)).toHaveAttribute('aria-pressed', 'true');
    await page.locator('.react-flow__node[aria-label*="Changes"]').click();
    await expectNothingChosen(app);
    await expect(nodes(app)).toHaveCount(all);
  });
}

test('an object between ends with the paths that a filter hides', async ({ app }) => {
  await app.mode('Impact').click();
  await change(app, 'table:CUSTOMERS');
  await app.node('CREDIT_LIMIT').click();
  await expect(app.path).toContainText('is a part of the target CUSTOMERS');
  const level = (name: string) => app.affected.getByRole('button', { name, exact: true });
  await level('D1').click();
  // Other paths still lead through it.
  await expect(app.path).toContainText('is a part of the target CUSTOMERS');
  for (const name of ['D2', 'D3', 'D4']) {
    await level(name).click();
  }
  await expect(nodes(app)).toHaveCount(1);
  await expectNothingChosen(app);
  await level('D1').click();
  await expectNothingChosen(app);
});

test('a procedure as target keeps its owner and the kind of paths apart', async ({ app }) => {
  await app.mode('Impact').click();
  await change(app, 'procedure:CREDITCHK.LOADLIMIT');
  await row(app, 'EDIIMPORT').click();
  await onlyPath(app).click();
  await app.node('CREDITCHK').click();
  await expect(app.path).toContainText('It owns the target, so it has the distance 0.');
  await expect(onlyPath(app)).toHaveAttribute('aria-pressed', 'true');
  await expect(nodes(app)).toHaveCount(2);
  await app.path.getByRole('button', { name: 'Clear selection' }).click();
  await expectNothingChosen(app);
  await expect(nodes(app)).toHaveCount(8);
});

test('the graph fits again after a change of the window, but not if the user chose another zoom', async ({ app, page }) => {
  const zoom = page.getByLabel('Zoom', { exact: true });
  await page.setViewportSize({ width: 1366, height: 768 });
  await app.mode('Impact').click();
  await expect(zoom).toHaveText('84%');
  await page.setViewportSize({ width: 1920, height: 1080 });
  await expect(zoom).toHaveText('110%');
  await page.setViewportSize({ width: 1366, height: 768 });
  await expect(zoom).toHaveText('84%');
  await page.getByRole('button', { name: 'Zoom out' }).click();
  await expect(zoom).toHaveText('70%');
  await page.setViewportSize({ width: 1920, height: 1080 });
  await expect(nodes(app).first()).toBeInViewport();
  await expect(zoom).toHaveText('70%');
});

test('steps of a path of 400 steps decide which part is visible', async ({ app, page }) => {
  await app.openReport('impact.json', impactOf(400, 1));
  await page.getByRole('searchbox').fill('S00399');
  await page.keyboard.press('Enter');
  await onlyPath(app).click();
  await expect(app.node('C00000S00399')).toHaveCount(1);
  await app.path.getByTestId('dep:1').getByRole('button').click();
  await expect(app.node('C00000S00000')).toBeInViewport();
  // The part has no space for the chosen entity, which stays chosen.
  await expect(app.node('C00000S00399')).toHaveCount(0);
  await expect(why(app, 'C00000S00399')).toBeVisible();
  await expect(onlyPath(app)).toHaveAttribute('aria-pressed', 'true');
  // An entity in the middle has a path of its own.
  await expect(app.node('C00000S00010')).not.toBeInViewport();
  await page.getByRole('button', { name: 'Fit' }).click();
  await app.node('C00000S00010').click();
  await expect(why(app, 'C00000S00010')).toBeVisible();
  await expect(app.path).toContainText('11 dependency steps');
  await expect(nodes(app)).toHaveCount(12);
  await expect(onlyPath(app)).toHaveAttribute('aria-pressed', 'true');
});
