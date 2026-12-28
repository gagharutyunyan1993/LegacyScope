// Times of the steps from a file to a picture, for the performance checks and the
// developer tools of the browser. They are never sent anywhere.

export type Step = 'load' | 'projection' | 'layout' | 'render';

export function record(step: Step, start: number): void {
  performance.measure(`legacyscope:${step}`, { start, end: performance.now() });
}
