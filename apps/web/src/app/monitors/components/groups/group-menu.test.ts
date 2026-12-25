import { describe, expect, it, vi } from "vitest";
import type { MonitorGroupModel } from "@/api/types.gen";
import { text } from "@/test-support/render-with-me";
import { groupMenuItems, type GroupActions, type GroupMenuItem } from "./group-menu";

const group = (id: string, name: string, parent_id = "", monitor_count = 1): MonitorGroupModel =>
  ({ id, name, parent_id, monitor_count }) as MonitorGroupModel;

const europe = group("a", "Europe");
const berlin = group("b", "Berlin", "a");
const racks = group("c", "Racks", "b");
const home = group("d", "Home", "", 0);
const groups = [europe, berlin, racks, home];

const actions = () => ({
  rename: vi.fn(),
  createInside: vi.fn(),
  move: vi.fn(),
  pause: vi.fn(),
  resume: vi.fn(),
  remove: vi.fn(),
});

const menu = (of: MonitorGroupModel, using: GroupActions = actions()) => groupMenuItems(text, of, groups, using);
const item = (items: GroupMenuItem[], key: string) => items.find((i) => i.key === key)!;
const targets = (of: MonitorGroupModel) =>
  item(menu(of), "move").children!.map((target) => [target.label, !!target.disabled]);

describe("a group's menu", () => {
  it("offers to rename, nest, move, pause, resume and delete", () => {
    expect(menu(berlin).map((i) => i.label)).toEqual([
      text("monitor_groups.rename"),
      text("monitor_groups.new_group_inside"),
      text("monitor_groups.move_to"),
      text("monitor_groups.pause_all"),
      text("monitor_groups.resume_all"),
      text("common.delete"),
    ]);
  });

  it("says that resuming resumes monitors paused one by one too", () => {
    expect(item(menu(europe), "resume").hint).toBe(text("monitor_groups.resume_all_hint"));
  });

  it("moves to the top level or another group, but never into itself or a group inside it", () => {
    expect(targets(europe)).toEqual([
      [text("monitor_groups.top_level"), true],
      ["Home", false],
    ]);
    expect(targets(racks)).toEqual([
      [text("monitor_groups.top_level"), false],
      ["Europe", false],
      ["Europe / Berlin", true],
      ["Home", false],
    ]);
  });

  it("has nothing to pause or resume in a group without monitors", () => {
    expect([item(menu(home), "pause").disabled, item(menu(home), "resume").disabled]).toEqual([true, true]);
    expect([item(menu(europe), "pause").disabled, item(menu(europe), "resume").disabled]).toEqual([false, false]);
  });

  it("does each thing to the group it was opened on", () => {
    const done = actions();
    const items = menu(berlin, done);

    for (const key of ["rename", "new_inside", "pause", "resume", "delete"]) item(items, key).onSelect!();
    item(items, "move").children![0].onSelect!();

    expect(done.rename).toHaveBeenCalledWith(berlin);
    expect(done.createInside).toHaveBeenCalledWith(berlin);
    expect(done.pause).toHaveBeenCalledWith(berlin);
    expect(done.resume).toHaveBeenCalledWith(berlin);
    expect(done.remove).toHaveBeenCalledWith(berlin);
    expect(done.move).toHaveBeenCalledWith(berlin, "");
  });
});
