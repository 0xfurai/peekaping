import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createThrottle } from "./throttle";

beforeEach(() => vi.useFakeTimers());
afterEach(() => vi.useRealTimers());

describe("createThrottle", () => {
  it("runs a moment after a call, not at once, so that the server has stored what was heard", () => {
    const run = vi.fn();
    const throttle = createThrottle(run, 3000, 500);

    throttle.call();
    expect(run).not.toHaveBeenCalled();
    vi.advanceTimersByTime(500);
    expect(run).toHaveBeenCalledTimes(1);
  });

  it("runs once for many calls, and at most once every interval after that", () => {
    const run = vi.fn();
    const throttle = createThrottle(run, 3000, 500);

    // A call every 100 ms for 10 seconds
    for (let i = 0; i < 100; i++) {
      throttle.call();
      vi.advanceTimersByTime(100);
    }

    // At 0.5 s, 3.5 s, 6.5 s and 9.5 s
    expect(run).toHaveBeenCalledTimes(4);
  });

  it("still runs for the last call of a burst", () => {
    const run = vi.fn();
    const throttle = createThrottle(run, 3000, 500);
    throttle.call();
    vi.advanceTimersByTime(600);

    throttle.call();
    vi.advanceTimersByTime(3000);

    expect(run).toHaveBeenCalledTimes(2);
  });

  it("runs nothing after being cancelled", () => {
    const run = vi.fn();
    const throttle = createThrottle(run, 3000, 500);

    throttle.call();
    throttle.cancel();
    vi.advanceTimersByTime(5000);

    expect(run).not.toHaveBeenCalled();
  });
});
