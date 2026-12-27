import { describe, expect, it } from "vitest";
import type { MonitorGroupModel, MonitorMonitorResponseDto } from "@/api/types.gen";
import { moveGroup, moveMonitorInList } from "./move-cache";

const monitor = (id: string, group_id: string) => ({ id, group_id }) as MonitorMonitorResponseDto;

// A cached list of a group's monitors: two loaded pages
const list = (...pages: MonitorMonitorResponseDto[][]) => ({
  pages: pages.map((data) => ({ data, message: "success" })),
  pageParams: pages.map((_, i) => i),
});
const ids = (data: ReturnType<typeof list>) => data.pages.map((page) => page.data.map((m) => m.id));

const europe = () => list([monitor("a", "europe"), monitor("b", "europe")], [monitor("c", "europe")]);

describe("moveMonitorInList", () => {
  const b = monitor("b", "europe");

  it("moves a monitor after another of its list, on whichever page that one is", () => {
    const moved = moveMonitorInList(europe(), "europe", b, { kind: "monitor", id: "b", groupId: "europe", afterId: "c" });

    expect(ids(moved)).toEqual([["a"], ["c", "b"]]);
  });

  it("takes a monitor that left out of its old list", () => {
    const moved = moveMonitorInList(europe(), "europe", b, { kind: "monitor", id: "b", groupId: "home" });

    expect(ids(moved)).toEqual([["a"], ["c"]]);
  });

  it("puts a monitor that arrived next to its neighbour, or first without one, in its new group", () => {
    const home = () => list([monitor("x", "home"), monitor("y", "home")]);
    const move = { kind: "monitor", id: "b", groupId: "home" } as const;

    expect(ids(moveMonitorInList(home(), "home", b, { ...move, beforeId: "y" }))).toEqual([["x", "b", "y"]]);
    expect(ids(moveMonitorInList(home(), "home", b, move))).toEqual([["b", "x", "y"]]);
    expect(moveMonitorInList(home(), "home", b, move).pages[0].data[0].group_id).toBe("home");
  });

  it("leaves the list of another group as it is", () => {
    const other = list([monitor("z", "lab")]);

    expect(moveMonitorInList(other, "lab", b, { kind: "monitor", id: "b", groupId: "home" })).toBe(other);
  });
});

describe("moveGroup", () => {
  const group = (id: string, parent_id = "") => ({ id, parent_id }) as MonitorGroupModel;
  const groups = [group("a"), group("b"), group("c"), group("inner", "a")];
  const places = (moved: MonitorGroupModel[]) => moved.map((g) => `${g.parent_id}/${g.id}`);

  it("puts a group before or after its neighbour, in the neighbour's parent", () => {
    expect(places(moveGroup(groups, { kind: "group", id: "c", parentId: "", beforeId: "a" }))).toEqual([
      "/c",
      "/a",
      "/b",
      "a/inner",
    ]);
    expect(places(moveGroup(groups, { kind: "group", id: "a", parentId: "", afterId: "b" }))).toEqual([
      "/b",
      "/a",
      "/c",
      "a/inner",
    ]);
  });

  it("puts a group first in a parent without a neighbour", () => {
    expect(places(moveGroup(groups, { kind: "group", id: "c", parentId: "a" }))).toEqual([
      "a/c",
      "/a",
      "/b",
      "a/inner",
    ]);
  });
});
