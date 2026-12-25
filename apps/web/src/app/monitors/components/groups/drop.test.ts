import { describe, expect, it } from "vitest";
import type { MonitorGroupModel } from "@/api/types.gen";
import { resolveDrop, type DragItem, type DropTarget } from "./drop";

const group = (id: string, parent_id = ""): MonitorGroupModel => ({ id, name: id, parent_id }) as MonitorGroupModel;

// Top level: europe, home, lab. Inside europe: berlin, paris. Inside berlin: racks.
const groups = [
  group("europe"),
  group("berlin", "europe"),
  group("racks", "berlin"),
  group("paris", "europe"),
  group("home"),
  group("lab"),
];

const monitor = (id: string, groupId: string, index: number) =>
  ({ kind: "monitor", id, groupId, index, name: id }) as const;
const groupItem = (id: string): DragItem => ({ kind: "group", id, name: id });

const drop = (item: DragItem, target: DropTarget, below = false) => resolveDrop(item, target, groups, below);

describe("dropping a monitor", () => {
  const dragged = monitor("m2", "europe", 1);

  it("on a later monitor of its group puts it after that one", () => {
    expect(drop(dragged, monitor("m3", "europe", 2))).toEqual({
      kind: "monitor",
      id: "m2",
      groupId: "europe",
      afterId: "m3",
    });
  });

  it("on an earlier monitor of its group puts it before that one", () => {
    expect(drop(dragged, monitor("m1", "europe", 0), true)).toEqual({
      kind: "monitor",
      id: "m2",
      groupId: "europe",
      beforeId: "m1",
    });
  });

  it("on a monitor elsewhere puts it before or after, by the half it is over", () => {
    const target = monitor("m9", "home", 0);

    expect(drop(dragged, target)).toEqual({ kind: "monitor", id: "m2", groupId: "home", beforeId: "m9" });
    expect(drop(dragged, target, true)).toEqual({ kind: "monitor", id: "m2", groupId: "home", afterId: "m9" });
  });

  it("on an ungrouped monitor takes it out of its group, next to that one", () => {
    expect(drop(dragged, monitor("m8", "", 0))).toEqual({ kind: "monitor", id: "m2", groupId: "", beforeId: "m8" });
  });

  it("on a group's header, or on an empty group, puts it in that group", () => {
    const into = { kind: "monitor", id: "m2", groupId: "racks" };

    expect(drop(dragged, { kind: "group", id: "racks" })).toEqual(into);
    expect(drop(dragged, { kind: "into", id: "racks" })).toEqual(into);
  });

  it("in the ungrouped area takes it out of its group", () => {
    expect(drop(dragged, { kind: "ungrouped" })).toEqual({ kind: "monitor", id: "m2", groupId: "" });
  });

  it("changes nothing on itself, on its own group, or in the ungrouped area when it is in no group", () => {
    expect(drop(dragged, dragged)).toBeNull();
    expect(drop(dragged, { kind: "group", id: "europe" })).toBeNull();
    expect(drop(monitor("m5", "", 0), { kind: "ungrouped" })).toBeNull();
  });
});

describe("dropping a group", () => {
  it("on a group beside it puts it before or after that one, by their order", () => {
    expect(drop(groupItem("home"), { kind: "group", id: "europe" })).toEqual({
      kind: "group",
      id: "home",
      parentId: "",
      beforeId: "europe",
    });
    expect(drop(groupItem("europe"), { kind: "group", id: "home" })).toEqual({
      kind: "group",
      id: "europe",
      parentId: "",
      afterId: "home",
    });
  });

  it("on a group of another parent puts it there, before or after, by the half it is over", () => {
    expect(drop(groupItem("home"), { kind: "group", id: "paris" })).toEqual({
      kind: "group",
      id: "home",
      parentId: "europe",
      beforeId: "paris",
    });
    expect(drop(groupItem("home"), { kind: "group", id: "paris" }, true)).toEqual({
      kind: "group",
      id: "home",
      parentId: "europe",
      afterId: "paris",
    });
  });

  it("on a group's 'move inside' puts it in that group", () => {
    expect(drop(groupItem("home"), { kind: "into", id: "berlin" })).toEqual({
      kind: "group",
      id: "home",
      parentId: "berlin",
    });
  });

  it("in the ungrouped area, or on an ungrouped monitor, puts it at the end of the top level", () => {
    const last = { kind: "group", id: "berlin", parentId: "", afterId: "lab" };

    expect(drop(groupItem("berlin"), { kind: "ungrouped" })).toEqual(last);
    expect(drop(groupItem("berlin"), monitor("m8", "", 0))).toEqual(last);
    expect(drop(groupItem("lab"), { kind: "ungrouped" })).toBeNull();
  });

  it("never puts a group into itself or a group inside it", () => {
    for (const id of ["europe", "berlin", "racks", "paris"]) {
      expect(drop(groupItem("europe"), { kind: "into", id }), id).toBeNull();
      expect(drop(groupItem("europe"), { kind: "group", id }), id).toBeNull();
    }
  });

  it("changes nothing on 'move inside' of the group it is in, or on a monitor in a group", () => {
    expect(drop(groupItem("berlin"), { kind: "into", id: "europe" })).toBeNull();
    expect(drop(groupItem("home"), monitor("m3", "europe", 0))).toBeNull();
  });
});
