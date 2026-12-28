import type { Page } from '@playwright/test';

interface Gate {
  held: boolean;
  failing: boolean;
  /** Questions to the worker, and answers that the page received. */
  asked: number;
  answered: number;
  waiting: (() => void)[];
}
type GatedWindow = Window & typeof globalThis & { layouts: Gate };

/**
 * Controls when the page receives an answer of the layout worker, so no test
 * depends on the speed of the computer. The page must be opened after `install`.
 */
export class Layouts {
  constructor(private readonly page: Page) {}

  async install() {
    await this.page.addInitScript(() => {
      const gate: Gate = { held: false, failing: false, asked: 0, answered: 0, waiting: [] };
      (window as unknown as GatedWindow).layouts = gate;
      window.Worker = class extends Worker {
        override postMessage(question: unknown) {
          gate.asked++;
          super.postMessage(question);
        }
        override set onmessage(receive: (answer: { data: unknown }) => void) {
          super.onmessage = ({ data }: MessageEvent) => {
            const answer = () => {
              gate.answered++;
              receive({ data: gate.failing ? { id: data.id, error: new Error('synthetic failure') } : data });
            };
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

  /** From now on, all layouts wait. */
  hold() {
    return this.page.evaluate(() => void ((window as unknown as GatedWindow).layouts.held = true));
  }

  /** Lets all layouts go, and waits until the page shows the last one. */
  async release({ failing = false } = {}) {
    await this.page.waitForFunction(() => {
      const { asked, answered, waiting } = (window as unknown as GatedWindow).layouts;
      return waiting.length === asked - answered;
    });
    await this.page.evaluate((isFailing) => {
      const gate = (window as unknown as GatedWindow).layouts;
      gate.held = false;
      gate.failing = isFailing;
      gate.waiting.splice(0).forEach((answer) => answer());
    }, failing);
    await this.settle();
    await this.page.evaluate(() => void ((window as unknown as GatedWindow).layouts.failing = false));
  }

  /** Waits until no layout is missing and the last one is painted. */
  async settle() {
    await this.page.waitForFunction(() => {
      const { asked, answered } = (window as unknown as GatedWindow).layouts;
      return asked === answered;
    });
    // ELK.js passes an answer on in a task of its own. Two pictures later, it is visible.
    await this.page.evaluate(() => new Promise<void>((resolve) => setTimeout(() => setTimeout(() => requestAnimationFrame(() => requestAnimationFrame(() => resolve()))))));
  }

  asked() {
    return this.page.evaluate(() => (window as unknown as GatedWindow).layouts.asked);
  }
}
