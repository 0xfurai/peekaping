import { describe, expect, it } from "vitest";
import type { MonitorGroupModel } from "@/api/types.gen";
import { buildGroupTree, groupOptions, subtreeIds } from "./tree";

const group = (id: string, name: string, parent_id = ""): MonitorGroupModel =>
  ({ id, name, parent_id }) as MonitorGroupModel;

// As the API lists them: in their order, whatever their depth
const groups = [group("b", "Berlin", "a"), group("a", "Europe"), group("c", "Racks", "b"), group("d", "Home")];

describe("buildGroupTree", () => {
  it("puts each group inside its parent, keeping the listed order", () => {
    const names = (nodes: ReturnType<typeof buildGroupTree>): unknown[] =>
      nodes.map((node) => [node.group.name, names(node.children)]);

    expect(names(buildGroupTree(groups))).toEqual([
      ["Europe", [["Berlin", [["Racks", []]]]]],
      ["Home", []],
    ]);
  });

  it("shows a group whose parent isn't listed at the top level", () => {
    expect(buildGroupTree([group("x", "Orphan", "gone")]).map((node) => node.group.id)).toEqual(["x"]);
  });
});

describe("groupOptions", () => {
  it("names a nested group after its parents, each parent before what is inside it", () => {
    expect(groupOptions(groups)).toEqual([
      { id: "a", label: "Europe" },
      { id: "b", label: "Europe / Berlin" },
      { id: "c", label: "Europe / Berlin / Racks" },
      { id: "d", label: "Home" },
    ]);
  });
});

describe("subtreeIds", () => {
  it("is the group and every group inside it", () => {
    expect([...subtreeIds(groups, "a")].sort()).toEqual(["a", "b", "c"]);
    expect([...subtreeIds(groups, "d")]).toEqual(["d"]);
  });
});
