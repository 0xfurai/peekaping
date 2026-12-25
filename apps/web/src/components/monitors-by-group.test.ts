import { describe, expect, it } from "vitest";
import type { MonitorGroupModel } from "@/api/types.gen";
import { MONITORS_BY_TAG_PAGE_SIZE } from "./monitors-by-tag";
import { readMonitorsInGroup } from "./monitors-by-group";

const group = (id: string, parent_id = "") => ({ id, parent_id }) as MonitorGroupModel;
const groups = [group("europe"), group("berlin", "europe"), group("racks", "berlin"), group("home")];
const monitor = (id: string) => ({ id, name: id });

describe("readMonitorsInGroup", () => {
  it("reads the monitors of the group and of every group inside it", async () => {
    const held: Record<string, { id: string; name: string }[]> = {
      europe: [monitor("website")],
      racks: [monitor("rack")],
      home: [monitor("router")],
    };
    const asked: string[] = [];

    const monitors = await readMonitorsInGroup(
      groups,
      "europe",
      async (groupId) => {
        asked.push(groupId);
        return held[groupId] ?? [];
      },
      "Unnamed"
    );

    expect(asked).toEqual(["europe", "berlin", "racks"]);
    expect(monitors).toEqual([
      { value: "website", label: "website" },
      { value: "rack", label: "rack" },
    ]);
  });

  it("reads a group on while a page is full", async () => {
    const full = Array.from({ length: MONITORS_BY_TAG_PAGE_SIZE }, (_, i) => monitor(`m${i}`));

    const monitors = await readMonitorsInGroup(
      groups,
      "home",
      async (_groupId, page) => (page === 0 ? full : [monitor("last")]),
      "Unnamed"
    );

    expect(monitors).toHaveLength(MONITORS_BY_TAG_PAGE_SIZE + 1);
  });
});
