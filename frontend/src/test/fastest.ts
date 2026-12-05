/**
 * The fastest of `runs` timed calls, in milliseconds. A frame-budget test asserts on this, not on a
 * mean: a busy machine slows some runs but not all, so the minimum measures the code, not the load.
 */
export function fastest(fn: () => unknown, runs = 15): number {
  fn(); // warm-up
  let best = Infinity;
  for (let i = 0; i < runs; i++) {
    const t0 = performance.now();
    fn();
    best = Math.min(best, performance.now() - t0);
  }
  return best;
}
