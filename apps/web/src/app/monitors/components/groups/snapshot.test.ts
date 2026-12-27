import { QueryClient } from "@tanstack/react-query";
import { describe, expect, it } from "vitest";
import { dropCachedData } from "@/lib/workspace-cache";
import { changeWithUndo } from "./snapshot";

const groups = [{ _id: "getMonitorGroups" }];
const lists = [{ _id: "getMonitors" }];
const both = [{ queryKey: groups }, { queryKey: lists }];

describe("changeWithUndo", () => {
  it("puts back what the queries held", () => {
    const client = new QueryClient();
    client.setQueryData(groups, "groups");
    client.setQueryData(lists, "lists");
    const undo = changeWithUndo(client, both, () => {
      client.setQueryData(groups, "moved");
      client.setQueryData(lists, "moved");
    });
    expect(client.getQueryData(groups)).toBe("moved");
    undo();

    expect(client.getQueryData(groups)).toBe("groups");
    expect(client.getQueryData(lists)).toBe("lists");
  });

  it("puts nothing back once the cache was emptied for another workspace or user", () => {
    const client = new QueryClient();
    client.setQueryData(groups, "the first workspace's groups");
    client.setQueryData(lists, "the first workspace's lists");
    const undo = changeWithUndo(client, both, () => client.setQueryData(groups, "moved"));

    dropCachedData(client, { keepMe: true });
    client.setQueryData(groups, "the second workspace's groups");
    undo();

    expect(client.getQueryData(groups)).toBe("the second workspace's groups");
    expect(client.getQueryData(lists)).toBeUndefined();
  });

  it("doesn't bring back a refused move when the move after it is refused too", () => {
    const client = new QueryClient();
    client.setQueryData(lists, { order: "saved" });
    const undoFirst = changeWithUndo(client, both, () => client.setQueryData(lists, { order: "first move" }));
    const undoSecond = changeWithUndo(client, both, () => client.setQueryData(lists, { order: "second move" }));

    undoFirst();
    expect(client.getQueryData(lists)).toEqual({ order: "second move" });
    undoSecond();

    expect(client.getQueryData(lists)).toEqual({ order: "saved" });
  });

  it("leaves what was written since, such as the order after another move", () => {
    const client = new QueryClient();
    client.setQueryData(groups, "groups");
    client.setQueryData(lists, "lists");
    const undo = changeWithUndo(client, both, () => {
      client.setQueryData(groups, "moved");
      client.setQueryData(lists, "moved");
    });

    client.setQueryData(lists, "saved by another move");
    undo();

    expect(client.getQueryData(groups)).toBe("groups");
    expect(client.getQueryData(lists)).toBe("saved by another move");
  });
});
