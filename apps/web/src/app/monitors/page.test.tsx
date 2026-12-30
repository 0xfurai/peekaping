import { describe, expect, it, vi } from "vitest";
import { Route, Routes } from "react-router-dom";
import type { MonitorGroupModel, MonitorMonitorResponseDto } from "@/api";
import {
  getMonitorGroupsQueryKey,
  getMonitorsInfiniteQueryKey,
  getTagsQueryKey,
} from "@/api/@tanstack/react-query.gen";
import { renderAs, text, WORKSPACE_ID } from "@/test-support/render-with-me";
import MonitorsPage from "./page";

vi.mock("@/lib/config", () => ({ getConfig: () => ({ API_URL: "" }) }));
vi.mock("@/context/timezone-context", () => ({
  useTimezone: () => ({ timezone: "UTC", setTimezone: () => {} }),
}));
vi.mock("@/context/websocket-context", () => ({
  useWorkspaceHeartbeats: () => {},
}));
vi.mock("@/hooks/useProbes", () => ({
  useProbes: () => ({
    hasRemoteProbe: false,
    monitorProbes: () => [],
    unsupportedProbeIds: () => [],
  }),
}));

const monitor = (over: Partial<MonitorMonitorResponseDto>): MonitorMonitorResponseDto =>
  ({
    id: "m1",
    name: "Checkout API",
    type: "http",
    interval: 60,
    timeout: 16,
    active: true,
    type_disabled: false,
    config: "{}",
    probe_ids: ["local"],
    locations: [],
    notification_ids: [],
    tag_ids: [],
    ...over,
  }) as MonitorMonitorResponseDto;

const renderMonitors = (
  search: string,
  query: NonNullable<Parameters<typeof getMonitorsInfiniteQueryKey>[0]>["query"],
  monitors: MonitorMonitorResponseDto[],
  groups: MonitorGroupModel[] = []
) =>
  renderAs(
    { instanceAdmin: false, role: "owner" },
    <Routes>
      <Route path="/w/:workspaceId/monitors" element={<MonitorsPage />} />
    </Routes>,
    `/w/${WORKSPACE_ID}/monitors${search}`,
    (queryClient) => {
      queryClient.setQueryData(getTagsQueryKey({ query: { limit: 100 } }), { data: [] });
      queryClient.setQueryData(getMonitorGroupsQueryKey(), { data: groups });
      queryClient.setQueryData(getMonitorsInfiniteQueryKey({ query }), {
        pages: [{ data: monitors }],
        pageParams: [0],
      });
    }
  );

describe("MonitorsPage", () => {
  it("renders the Type filter and loads the ungrouped monitors, without a type filter, by default", () => {
    const html = renderMonitors(
      "",
      { limit: 20, group_id: "none" },
      [monitor({ id: "m1", name: "Checkout HTTP", type: "http" })]
    );

    expect(html).toMatch(new RegExp(`id="type-filter"[^>]*aria-label="${text("forms.labels.monitor_type")}"`));
    expect(html).toContain(text("forms.labels.monitor_type"));
    expect(html).toContain("Checkout HTTP");
    expect(html).not.toContain(text("common.clear_all_filters"));
  });

  it("shows the monitor icon beside the name", () => {
    const html = renderMonitors("", { limit: 20, group_id: "none" }, [monitor({ icon: "🛒" })]);
    expect(html).toContain("🛒</bdi>Checkout API");
  });

  it("queries with the URL type parameter and shows Clear all filters", () => {
    const html = renderMonitors(
      "?type=http",
      { limit: 20, q: undefined, active: undefined, status: undefined, tag_ids: undefined, type: "http" },
      [monitor({ id: "m1", name: "Filtered HTTP", type: "http" })]
    );

    expect(html).toContain("Filtered HTTP");
    expect(html).toContain(text("common.clear_all_filters"));
  });

  it("combines type with active and status URL filters", () => {
    const html = renderMonitors(
      "?type=push&active=active&status=down",
      { limit: 20, q: undefined, active: true, status: 0, tag_ids: undefined, type: "push" },
      [monitor({ id: "m2", name: "Cron Push", type: "push" })]
    );

    expect(html).toContain("Cron Push");
    expect(html).toContain(text("common.clear_all_filters"));
  });

  const europe = { id: "g1", name: "Europe", parent_id: "", status: 1, monitor_count: 1, running_monitor_count: 1 };

  it("shows the groups while nothing filters the list", () => {
    const html = renderMonitors("", { limit: 20, group_id: "none" }, [monitor({ name: "Loose" })], [
      europe as MonitorGroupModel,
    ]);

    expect(html).toContain('data-testid="monitor-group"');
    expect(html.indexOf("Europe")).toBeLessThan(html.indexOf("Loose"));
  });

  it.each([
    ["?search=web", { q: "web" }],
    ["?active=inactive", { active: false }],
    ["?status=up", { status: 1 }],
    ["?type=http", { type: "http" }],
    ["?tags=t1", { tag_ids: "t1" }],
  ])("shows a flat list, without the groups, when filtered by %s", (search, query) => {
    const html = renderMonitors(search, { limit: 20, ...query }, [monitor({ name: "Grouped one", group_id: "g1" })], [
      europe as MonitorGroupModel,
    ]);

    expect(html).toContain("Grouped one");
    expect(html).not.toContain('data-testid="monitor-group"');
    expect(html).not.toContain(text("monitor_groups.new_group"));
  });
});
