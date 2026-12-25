import { QueryClient } from "@tanstack/react-query";
import { describe, expect, it } from "vitest";
import { dropCachedData } from "@/lib/workspace-cache";
import { takeSnapshot } from "./snapshot";

const groups = [{ _id: "getMonitorGroups" }];
const lists = [{ _id: "getMonitors" }];

describe("takeSnapshot", () => {
  it("puts back what the queries held", () => {
    const client = new QueryClient();
    client.setQueryData(groups, "groups");
    client.setQueryData(lists, "lists");
    const restore = takeSnapshot(client, { queryKey: groups }, { queryKey: lists });

    client.setQueryData(groups, "moved");
    client.setQueryData(lists, "moved");
    restore();

    expect(client.getQueryData(groups)).toBe("groups");
    expect(client.getQueryData(lists)).toBe("lists");
  });

  it("puts nothing back once the cache was emptied for another workspace or user", () => {
    const client = new QueryClient();
    client.setQueryData(groups, "the first workspace's groups");
    client.setQueryData(lists, "the first workspace's lists");
    const restore = takeSnapshot(client, { queryKey: groups }, { queryKey: lists });

    dropCachedData(client, { keepMe: true });
    client.setQueryData(groups, "the second workspace's groups");
    restore();

    expect(client.getQueryData(groups)).toBe("the second workspace's groups");
    expect(client.getQueryData(lists)).toBeUndefined();
  });
});
