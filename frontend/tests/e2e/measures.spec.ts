// The checks of large projects are only true if they measure the right graph.
import { manySelects } from '../synthetic';
import { beginMeasuring, endMeasuring } from './measures';
import { expect, test } from './page';

type HeldWindow = Window & typeof globalThis & { heldFrames: { isHeld: boolean; waiting: Map<number, FrameRequestCallback> } };

test('the end of the rendering of the demo does not count for the next report', async ({ app, page }) => {
  // The demo is visible, but the frames in which its rendering ends do not come.
  await page.addInitScript(() => {
    const frames: HeldWindow['heldFrames'] = { isHeld: true, waiting: new Map() };
    (window as unknown as HeldWindow).heldFrames = frames;
    const [request, cancel] = [window.requestAnimationFrame.bind(window), window.cancelAnimationFrame.bind(window)];
    let last = -1;
    window.requestAnimationFrame = (callback) => {
      if (!frames.isHeld) {
        return request(callback);
      }
      frames.waiting.set(last, callback);
      return last--;
    };
    window.cancelAnimationFrame = (id) => {
      if (!frames.waiting.delete(id)) {
        cancel(id);
      }
    };
  });
  await app.open();
  await expect.poll(() => page.evaluate(() => performance.getEntriesByName('legacyscope:layout').length)).toBe(1);
  await expect.poll(() => page.evaluate(() => (window as unknown as HeldWindow).heldFrames.waiting.size)).toBeGreaterThan(0);
  expect(await page.evaluate(() => performance.getEntriesByName('legacyscope:render').length)).toBe(0);

  let hasBegun = false;
  const beginning = beginMeasuring(page).finally(() => (hasBegun = true));
  // Several looks at the page, while the demo is not painted.
  for (let look = 0; look < 5; look++) {
    await page.evaluate(() => new Promise((resolve) => setTimeout(resolve, 50)));
    expect(hasBegun).toBe(false);
  }
  await page.evaluate(() => {
    const { heldFrames: frames } = window as unknown as HeldWindow;
    frames.isHeld = false;
    [...frames.waiting.values()].forEach((callback) => requestAnimationFrame(callback));
    frames.waiting.clear();
  });
  const begin = await beginning;
  await app.openReport('next.json', manySelects(10));
  await expect(app.project).toHaveText('Synthetic');
  await expect(app.node('BIG')).toBeVisible();
  const { times, total } = await endMeasuring(page, begin);
  expect(Object.values(times).reduce((sum, time) => sum + time)).toBeLessThanOrEqual(total + 2);
});
