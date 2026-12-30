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

function stubStorage() {
  const items = new Map<string, string>();
  const setItem = vi.fn((key: string, value: string) => items.set(key, value));
  vi.stubGlobal("localStorage", {
    getItem: (key: string) => items.get(key) ?? null,
    setItem,
  });
  return setItem;
}

it("keeps a user's filters separate from other accounts and workspaces", () => {
  stubStorage();
  expect(writeViews("u1", "w1", [view])).toBe(true);
  expect(readViews("u1", "w1")).toEqual([view]);
  expect(readViews("u1", "w2")).toEqual([]);
  expect(readViews("u2", "w1")).toEqual([]);
});

it.each(["active", "status"])(
  "preserves saved views when a new view has an invalid %s filter",
  (filter) => {
    const setItem = stubStorage();
    expect(writeViews("u1", "w1", [view])).toBe(true);

    const invalid = { ...view, name: "Staging", [filter]: "invalid" };
    expect(writeViews("u1", "w1", [view, invalid])).toBe(false);
    expect(setItem).toHaveBeenCalledTimes(1);
    expect(readViews("u1", "w1")).toEqual([view]);
  }
);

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
