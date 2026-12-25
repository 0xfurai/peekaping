import { afterEach, describe, expect, it, vi } from "vitest";
import { readCollapsed, writeCollapsed } from "./open-state";

const memoryStorage = () => {
  const items = new Map<string, string>();
  return {
    getItem: (key: string) => items.get(key) ?? null,
    setItem: (key: string, value: string) => void items.set(key, value),
    items,
  };
};

afterEach(() => vi.unstubAllGlobals());

describe("the remembered open state", () => {
  it("starts with every group open", () => {
    vi.stubGlobal("localStorage", memoryStorage());

    expect(readCollapsed("w1").size).toBe(0);
  });

  it("remembers the collapsed groups of each workspace on its own", () => {
    vi.stubGlobal("localStorage", memoryStorage());

    writeCollapsed("w1", new Set(["a", "b"]));

    expect([...readCollapsed("w1")]).toEqual(["a", "b"]);
    expect(readCollapsed("w2").size).toBe(0);
  });

  it("opens everything when storage is unavailable, and writing does not throw", () => {
    const refuse = () => {
      throw new Error("SecurityError");
    };
    vi.stubGlobal("localStorage", { getItem: refuse, setItem: refuse });

    expect(readCollapsed("w1").size).toBe(0);
    expect(() => writeCollapsed("w1", new Set(["a"]))).not.toThrow();
  });

  it("opens everything when what is stored is not a list of ids", () => {
    const storage = memoryStorage();
    vi.stubGlobal("localStorage", storage);
    writeCollapsed("w1", new Set(["a"]));
    const [key] = [...storage.items.keys()];

    for (const stored of ["not json", '{"a":true}', "[1,null]"]) {
      storage.items.set(key, stored);
      expect(readCollapsed("w1").size, stored).toBe(0);
    }
  });
});
