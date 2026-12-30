import { afterEach, expect, it, vi } from "vitest";
import { readViews, writeViews, type MonitorView } from "./saved-views";

const view: MonitorView = {
  name: "Production",
  search: "web & api",
  type: "http",
  tags: ["a", "b"],
  active: "active",
  status: "down",
};

afterEach(() => vi.unstubAllGlobals());

it("keeps a user's filters separate from other accounts and workspaces", () => {
  const items = new Map<string, string>();
  vi.stubGlobal("localStorage", {
    getItem: (key: string) => items.get(key) ?? null,
    setItem: (key: string, value: string) => items.set(key, value),
  });
  expect(writeViews("u1", "w1", [view])).toBe(true);
  expect(readViews("u1", "w1")).toEqual([view]);
  expect(readViews("u1", "w2")).toEqual([]);
  expect(readViews("u2", "w1")).toEqual([]);
});

it.each(["{", "null", '[{}]', JSON.stringify([{ ...view, tags: 3 }])])(
  "ignores invalid stored views (%s)",
  (stored) => {
    vi.stubGlobal("localStorage", { getItem: () => stored });
    expect(readViews("u1", "w1")).toEqual([]);
  }
);

it("reports a failed write when storage is blocked", () => {
  const blocked = () => { throw new Error("Storage blocked"); };
  vi.stubGlobal("localStorage", { getItem: blocked, setItem: blocked });
  expect(readViews("u1", "w1")).toEqual([]);
  expect(writeViews("u1", "w1", [view])).toBe(false);
});
