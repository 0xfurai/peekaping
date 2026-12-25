import { describe, expect, it } from "vitest";
import type { MonitorGroupModel } from "@/api/types.gen";
import { announceDrop } from "./announce";
import { resolveDrop, type DragItem, type DropTarget } from "./drop";

const groups = [
  { id: "g1", name: "Europe", parent_id: "" },
  { id: "g2", name: "Home", parent_id: "" },
] as MonitorGroupModel[];

const t = (key: string, vars?: Record<string, unknown>) => `${key}|${vars?.name}|${vars?.target ?? ""}`;

const website: DragItem = { kind: "monitor", id: "m1", groupId: "g1", index: 0, name: "Website" };
const rack: DropTarget = { kind: "monitor", id: "m2", groupId: "g1", index: 1, name: "Rack" };
const europe: DragItem = { kind: "group", id: "g1", name: "Europe" };

const said = (item: DragItem, target: DropTarget) =>
  announceDrop(t, item, target, resolveDrop(item, target, groups, false), groups);

describe("announceDrop", () => {
  it("says where the dragged one goes", () => {
    expect(said(website, rack)).toBe("monitor_groups.drag_after|Website|Rack");
    expect(said(website, { kind: "group", id: "g2" })).toBe("monitor_groups.drag_into|Website|Home");
    expect(said(website, { kind: "ungrouped" })).toBe("monitor_groups.drag_ungroup|Website|");
    expect(said(europe, { kind: "group", id: "g2" })).toBe("monitor_groups.drag_after|Europe|Home");
    expect(said(europe, { kind: "into", id: "g2" })).toBe("monitor_groups.drag_into|Europe|Home");
    expect(said(europe, { kind: "ungrouped" })).toBe("monitor_groups.drag_top_level|Europe|");
  });

  it("says that nothing moves where a drop would change nothing", () => {
    expect(said(website, website)).toBe("monitor_groups.drag_no_change|Website|");
    expect(announceDrop(t, website, null, null, groups)).toBe("monitor_groups.drag_no_change|Website|");
  });
});
