import { describe, expect, it } from "vitest";
import {
  addNewMonitors,
  addSection,
  layoutFromStatusPage,
  moveMonitor,
  moveSection,
  removeSection,
  resolveDrop,
  setMonitors,
  toPayload,
  type PageLayout,
} from "./section-layout";

const monitor = (id: string) => ({ value: id, label: id.toUpperCase() });
const list = (...ids: string[]) => ids.map(monitor);

// The page's monitors as "outside | name: ids | name: ids"
const shape = (layout: PageLayout) =>
  [
    layout.monitors.map((m) => m.value).join(" "),
    ...layout.sections.map((s) => `${s.name}: ${s.monitors.map((m) => m.value).join(" ")}`),
  ].join(" | ");

const page = (): PageLayout => ({
  monitors: list("a", "b"),
  sections: [
    { key: "web", name: "Web", monitors: list("c", "d") },
    { key: "db", name: "Db", monitors: list("e") },
  ],
});

describe("layoutFromStatusPage", () => {
  it("keeps the server's order, whatever order the monitors were read in", () => {
    const layout = layoutFromStatusPage(
      ["b", "a", "d", "c"],
      [{ id: "s1", name: "Web", monitor_ids: ["d", "c"] }],
      list("c", "a", "d", "b")
    );
    expect(shape(layout)).toBe("b a | Web: d c");
    expect(layout.sections[0].key).toBe("s1");
  });

  it("leaves out a monitor that wasn't read, and keeps an empty section", () => {
    const layout = layoutFromStatusPage(
      ["a", "gone"],
      [{ id: "s1", name: "Web", monitor_ids: ["gone"] }],
      list("a")
    );
    expect(shape(layout)).toBe("a | Web: ");
  });

  it("is a page without sections when the server names none", () => {
    expect(layoutFromStatusPage(["a"], [], list("a"))).toEqual({ monitors: list("a"), sections: [] });
  });
});

describe("toPayload", () => {
  it("lists every monitor in monitor_ids, those in no section first, beside the sections", () => {
    expect(toPayload(page())).toEqual({
      monitor_ids: ["a", "b", "c", "d", "e"],
      sections: [
        { name: "Web", monitor_ids: ["c", "d"] },
        { name: "Db", monitor_ids: ["e"] },
      ],
    });
  });

  it("sends an empty list of sections for a page without them", () => {
    expect(toPayload({ monitors: list("b", "a"), sections: [] })).toEqual({ monitor_ids: ["b", "a"], sections: [] });
  });
});

describe("setMonitors", () => {
  it("moves a picked monitor out of the section it was in, never listing it twice", () => {
    expect(shape(setMonitors(page(), "db", list("e", "c")))).toBe("a b | Web: d | Db: e c");
  });

  it("moves a picked monitor out of a section to outside them", () => {
    expect(shape(setMonitors(page(), "", list("a", "b", "e")))).toBe("a b e | Web: c d | Db: ");
  });

  it("takes a monitor that is no longer listed off the page", () => {
    expect(shape(setMonitors(page(), "web", list("d")))).toBe("a b | Web: d | Db: e");
  });
});

describe("addNewMonitors", () => {
  it("adds only the monitors that aren't on the page, once, in no section", () => {
    expect(shape(addNewMonitors(page(), list("c", "f", "a", "f", "g")))).toBe("a b f g | Web: c d | Db: e");
  });
});

describe("addSection", () => {
  it("moves the monitors the new section brings out of where they were", () => {
    const added = addSection(page(), { key: "new", name: "Europe", monitors: list("f", "b", "e") });
    expect(shape(added)).toBe("a | Web: c d | Db:  | Europe: f b e");
  });

  // A group's monitors are read group by group, so one that moves meanwhile can come twice
  it("takes a monitor it is given twice once", () => {
    const added = addSection(page(), { key: "new", name: "Europe", monitors: list("f", "b", "f") });
    expect(shape(added)).toBe("a | Web: c d | Db: e | Europe: f b");
  });
});

describe("removeSection", () => {
  it("keeps the section's monitors on the page, after those in no section", () => {
    expect(shape(removeSection(page(), "web"))).toBe("a b c d | Db: e");
  });
});

describe("moveSection", () => {
  it("moves a section up and down", () => {
    expect(shape(moveSection(page(), "db", -1))).toBe("a b | Db: e | Web: c d");
    expect(shape(moveSection(page(), "web", 1))).toBe("a b | Db: e | Web: c d");
  });

  it("leaves the first one up and the last one down where they are", () => {
    expect(moveSection(page(), "web", -1)).toEqual(page());
    expect(moveSection(page(), "db", 1)).toEqual(page());
  });
});

describe("a drop", () => {
  // What the page looks like after dropping the monitor there, or null when nothing changes. below
  // is which half of the row the pointer is on, and undefined for the keyboard.
  const drop = (id: string, place: Parameters<typeof resolveDrop>[2], below?: boolean) => {
    const to = resolveDrop(page(), id, place, below);
    return to && shape(moveMonitor(page(), id, to.key, to.index));
  };

  it("reorders within a list: the keyboard takes the row's place, the pointer goes by its half", () => {
    expect(drop("a", { kind: "row", id: "b" })).toBe("b a | Web: c d | Db: e");
    expect(drop("b", { kind: "row", id: "a" })).toBe("b a | Web: c d | Db: e");
    expect(drop("a", { kind: "row", id: "b" }, true)).toBe("b a | Web: c d | Db: e");
    expect(drop("a", { kind: "row", id: "b" }, false)).toBeNull();
  });

  it("moves into another section, before the row or after it", () => {
    expect(drop("a", { kind: "row", id: "d" })).toBe("b | Web: c a d | Db: e");
    expect(drop("a", { kind: "row", id: "d" }, true)).toBe("b | Web: c d a | Db: e");
  });

  it("appends to a list at its end, an empty one and the one outside sections too", () => {
    expect(drop("a", { kind: "end", key: "db" })).toBe("b | Web: c d | Db: e a");
    expect(drop("c", { kind: "end", key: "" })).toBe("a b c | Web: d | Db: e");
    expect(drop("a", { kind: "end", key: "" }, false)).toBe("b a | Web: c d | Db: e");
  });

  it("changes nothing on itself, at the end it is at, and at its own list's end by keyboard", () => {
    expect(drop("a", { kind: "row", id: "a" })).toBeNull();
    expect(drop("b", { kind: "end", key: "" }, false)).toBeNull();
    // The keyboard reaches that place on the last row
    expect(drop("a", { kind: "end", key: "" })).toBeNull();
  });
});
