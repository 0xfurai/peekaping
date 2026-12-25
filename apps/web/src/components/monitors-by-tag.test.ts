import { describe, expect, it } from "vitest";
import { addMonitors, MONITORS_BY_TAG_PAGE_SIZE, readMonitorsWithTag } from "./monitors-by-tag";

const monitor = (n: number) => ({ id: `m${n}`, name: `Monitor ${n}` });

describe("readMonitorsWithTag", () => {
  it("reads one page when it comes back short", async () => {
    const pages: number[] = [];
    const monitors = await readMonitorsWithTag(async (page) => {
      pages.push(page);
      return [monitor(1), monitor(2)];
    }, "Unnamed");

    expect(pages).toEqual([0]);
    expect(monitors).toEqual([
      { value: "m1", label: "Monitor 1" },
      { value: "m2", label: "Monitor 2" },
    ]);
  });

  it("reads on while a page is full", async () => {
    const full = Array.from({ length: MONITORS_BY_TAG_PAGE_SIZE }, (_, i) => monitor(i));
    const pages: number[] = [];
    const monitors = await readMonitorsWithTag(async (page, limit) => {
      pages.push(page);
      expect(limit).toBe(MONITORS_BY_TAG_PAGE_SIZE);
      return page === 0 ? full : [monitor(MONITORS_BY_TAG_PAGE_SIZE)];
    }, "Unnamed");

    expect(pages).toEqual([0, 1]);
    expect(monitors).toHaveLength(MONITORS_BY_TAG_PAGE_SIZE + 1);
  });

  it("names a monitor without a name, and skips one without an id", async () => {
    const monitors = await readMonitorsWithTag(async () => [{ id: "m1" }, { name: "No id" }], "Unnamed");

    expect(monitors).toEqual([{ value: "m1", label: "Unnamed" }]);
  });
});

describe("addMonitors", () => {
  it("adds the monitors after the ones already chosen", () => {
    const chosen = [{ value: "a", label: "A" }];

    expect(addMonitors(chosen, [{ value: "b", label: "B" }])).toEqual([
      { value: "a", label: "A" },
      { value: "b", label: "B" },
    ]);
  });

  it("adds a monitor that is already chosen, or listed twice, only once", () => {
    const chosen = [{ value: "a", label: "A" }];
    const tagged = [
      { value: "b", label: "B" },
      { value: "a", label: "A" },
      { value: "b", label: "B" },
    ];

    expect(addMonitors(chosen, tagged)).toEqual([
      { value: "a", label: "A" },
      { value: "b", label: "B" },
    ]);
  });
});
