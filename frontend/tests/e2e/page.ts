import { expect, test as base, type Locator, type Page } from '@playwright/test';
import { fileURLToPath } from 'node:url';

export const fixturePath = (name: string) => fileURLToPath(new URL(`../fixtures/${name}.json`, import.meta.url));

export class ExplorerPage {
  readonly page: Page;

  constructor(page: Page) {
    this.page = page;
  }

  get inspector() {
    return this.page.getByRole('complementary', { name: 'Inspector' });
  }

  get explorer() {
    return this.page.getByRole('complementary', { name: 'Explorer' });
  }

  get affected() {
    return this.page.getByRole('complementary', { name: 'Affected entities' });
  }

  get path() {
    return this.page.getByRole('complementary', { name: 'Impact path' });
  }

  /** The numbers above the graph, for example "9 Affected entities". */
  get summary() {
    return this.page.getByRole('region', { name: 'Impact analysis' }).first();
  }

  mode(name: 'Overview' | 'Detailed' | 'Impact') {
    return this.page.getByRole('button', { name, exact: true });
  }

  /** The names of all objects in the graph. */
  async names() {
    return (await this.page.locator('.react-flow__node').evaluateAll((nodes) => nodes.map((node) => node.getAttribute('data-id')!.replace(/^\w+:/, '')))).sort();
  }

  get project() {
    return this.page.getByTestId('project');
  }

  get visible() {
    return this.page.getByTestId('visible');
  }

  node(name: string) {
    return this.page.locator(`.react-flow__node[aria-label$=" ${name}"]`);
  }

  edge(source: string, target: string) {
    return this.page.locator(`.react-flow__edge[aria-label^="${source} to ${target},"]`);
  }

  async open() {
    await this.page.goto('/');
    await expect(this.node('CREDITCHK')).toBeVisible();
  }

  /** Opens a report, and waits until the page shows it or an error. Until then it still shows the report before. */
  async openFile(file: Parameters<Locator['setInputFiles']>[0]) {
    await this.page.getByTestId('file').setInputFiles(file);
    await this.waitForLoading();
  }

  /** Loads the demo project, and waits like openFile(). The project before is often the same one, so nothing else shows the difference. */
  async loadDemo() {
    await this.page.getByRole('button', { name: 'Load demo' }).click();
    await this.waitForLoading();
  }

  private async waitForLoading() {
    // The indicator is next to the input. A project or a file can have the same name.
    await expect(this.page.getByTestId('file').locator('..').getByText('Loading…', { exact: true })).toHaveCount(0);
  }

  async openReport(name: string, report: unknown) {
    const buffer = Buffer.from(typeof report === 'string' ? report : JSON.stringify(report));
    await this.openFile({ name, mimeType: 'application/json', buffer });
  }

  /** Where the objects of the graph are, for example to see that they stay. */
  async positions(): Promise<Record<string, string>> {
    return this.page.locator('.react-flow__node').evaluateAll((nodes) => Object.fromEntries(nodes.map((node) => [node.getAttribute('data-id'), (node as HTMLElement).style.transform])));
  }
}

/** Every test also fails if the page reports an error or leaves its own server. */
export const test = base.extend<{ app: ExplorerPage }>({
  app: async ({ page, baseURL }, use) => {
    const problems: string[] = [];
    page.on('pageerror', (error) => problems.push(error.message));
    page.on('console', (message) => {
      if (message.type() === 'error' || message.type() === 'warning') {
        problems.push(message.text());
      }
    });
    page.on('request', (request) => {
      const isOwn = request.url().startsWith(`${baseURL}/`) || request.url().startsWith('data:');
      if (!isOwn || request.method() !== 'GET' || request.postData() !== null) {
        problems.push(`${request.method()} ${request.url()}`);
      }
    });
    page.on('websocket', (socket) => problems.push(`WebSocket ${socket.url()}`));
    const app = new ExplorerPage(page);
    await app.open();
    await use(app);
    expect(problems).toEqual([]);
  },
});

export { expect };

/** How far an object is outside of the graph, in pixels; 0 if all of it is visible. */
export async function outside(app: ExplorerPage, node: Locator): Promise<number> {
  const area = (await app.page.locator('.react-flow').boundingBox())!;
  const box = await node.boundingBox();
  return box ? Math.max(0, area.x - box.x, area.y - box.y, box.x + box.width - area.x - area.width, box.y + box.height - area.y - area.height) : Infinity;
}

/** The part of the graph that is visible, and its zoom. */
export const viewport = (app: ExplorerPage) => app.page.locator('.react-flow__viewport').evaluate((element) => (element as HTMLElement).style.transform);
