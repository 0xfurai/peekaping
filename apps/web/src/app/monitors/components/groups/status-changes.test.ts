import { describe, expect, it } from "vitest";
import { createStatusChanges } from "./status-changes";

const DOWN = 0;
const UP = 1;
const PENDING = 2;

const beat = (status: number, over = {}) => ({
  monitor_id: "m",
  probe_id: "local",
  status,
  important: false,
  ...over,
});

describe("createStatusChanges", () => {
  it("counts a change to Pending, which isn't important", () => {
    const changed = createStatusChanges();
    changed(beat(UP));
    expect(changed(beat(UP))).toBe(false);
    expect(changed(beat(PENDING))).toBe(true);
    expect(changed(beat(PENDING))).toBe(false);
    expect(changed(beat(UP))).toBe(true);
  });

  it("counts the first heartbeat of a monitor, and every important one", () => {
    const changed = createStatusChanges();
    expect(changed(beat(DOWN))).toBe(true);
    expect(changed(beat(DOWN, { important: true }))).toBe(true);
  });

  it("keeps probes and monitors apart", () => {
    const changed = createStatusChanges();
    changed(beat(UP));
    changed(beat(DOWN, { probe_id: "remote" }));
    changed(beat(DOWN, { monitor_id: "other" }));
    expect(changed(beat(UP))).toBe(false);
  });
});
