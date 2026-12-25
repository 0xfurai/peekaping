import { afterEach, describe, expect, it, vi } from "vitest";
import { Route, Routes } from "react-router-dom";
import type { QueryClient } from "@tanstack/react-query";
import type { MonitorGroupModel, MonitorMonitorResponseDto } from "@/api";
import { getMonitorGroupsQueryKey, getMonitorsInfiniteQueryKey } from "@/api/@tanstack/react-query.gen";
import { renderAs, text, WORKSPACE_ID } from "@/test-support/render-with-me";
import GroupedMonitorList from "./grouped-monitor-list";

vi.mock("@/lib/config", () => ({ getConfig: () => ({ API_URL: "" }) }));
vi.mock("@/context/timezone-context", () => ({
  useTimezone: () => ({ timezone: "UTC", setTimezone: () => {} }),
}));
vi.mock("@/context/websocket-context", () => ({ useWorkspaceHeartbeats: () => {} }));
vi.mock("@/hooks/useProbes", () => ({
  useProbes: () => ({ hasRemoteProbe: false, monitorProbes: () => [], unsupportedProbeIds: () => [] }),
}));

afterEach(() => vi.unstubAllGlobals());

const group = (over: Partial<MonitorGroupModel>): MonitorGroupModel =>
  ({
    id: "g1",
    name: "Europe",
    parent_id: "",
    position: 0,
    status: 1,
    monitor_count: 1,
    running_monitor_count: 1,
    ...over,
  }) as MonitorGroupModel;

const monitor = (id: string, name: string, group_id = ""): MonitorMonitorResponseDto =>
  ({
    id,
    name,
    group_id,
    type: "http",
    interval: 60,
    active: true,
    type_disabled: false,
    config: "{}",
    probe_ids: ["local"],
  }) as MonitorMonitorResponseDto;

// Puts the groups, and the monitors of each group that has them, in the cache
const seed =
  (groups: MonitorGroupModel[], monitors: Record<string, MonitorMonitorResponseDto[]>) =>
  (queryClient: QueryClient) => {
    queryClient.setQueryData(getMonitorGroupsQueryKey(), { data: groups });
    for (const [groupId, list] of Object.entries(monitors)) {
      queryClient.setQueryData(getMonitorsInfiniteQueryKey({ query: { limit: 20, group_id: groupId } }), {
        pages: [{ data: list }],
        pageParams: [0],
      });
    }
  };

const render = (
  groups: MonitorGroupModel[],
  monitors: Record<string, MonitorMonitorResponseDto[]> = {}
) =>
  renderAs(
    { instanceAdmin: false, role: "member" },
    <Routes>
      <Route path="/w/:workspaceId/monitors" element={<GroupedMonitorList />} />
    </Routes>,
    `/w/${WORKSPACE_ID}/monitors`,
    seed(groups, monitors)
  );

const europe = group({ id: "g1", name: "Europe", monitor_count: 2, running_monitor_count: 2 });
const berlin = group({ id: "g2", name: "Berlin", parent_id: "g1", status: 0 });
const loaded = {
  g1: [monitor("m1", "Website", "g1")],
  g2: [monitor("m2", "Rack", "g2")],
  none: [monitor("m3", "Loose monitor")],
};

// Collapsed groups, as the browser would have stored them
const stored = (ids: string[]) => vi.stubGlobal("localStorage", { getItem: () => JSON.stringify(ids), setItem: () => {} });

// The header button of a group, as the markup has it
const toggle = (html: string, name: string) =>
  [...html.matchAll(/<button[^>]*aria-expanded="(true|false)"[^>]*>.*?<\/button>/g)].find((m) =>
    m[0].includes(`>${name}<`)
  );

describe("GroupedMonitorList", () => {
  it("shows the groups first, inner ones inside, then the ungrouped monitors", () => {
    const html = render([europe, berlin], loaded);

    const places = [">Europe<", ">Berlin<", ">Rack<", ">Website<", ">Loose monitor<"].map((s) => html.indexOf(s));
    expect(places.every((place) => place >= 0)).toBe(true);
    expect([...places].sort((a, b) => a - b)).toEqual(places);
  });

  it("shows each group's status and how many of its monitors run", () => {
    const html = render([europe, berlin], loaded);

    expect(toggle(html, "Europe")?.[0]).toContain("2 of 2 running");
    expect(toggle(html, "Europe")?.[0]).toContain(text("monitors.view.status.up"));
    expect(toggle(html, "Berlin")?.[0]).toContain(text("monitors.view.status.down"));
  });

  it("shows a group with no status as nothing running, never as Up", () => {
    const html = render([group({ status: null, monitor_count: 1, running_monitor_count: 0 })], { g1: [], none: [] });

    expect(toggle(html, "Europe")?.[0]).toContain(text("monitor_groups.nothing_running"));
    expect(toggle(html, "Europe")?.[0]).not.toContain(`>${text("monitors.view.status.up")}<`);
  });

  it("opens every group that was never closed", () => {
    const html = render([europe, berlin], loaded);

    expect(toggle(html, "Europe")?.[1]).toBe("true");
    expect(toggle(html, "Berlin")?.[1]).toBe("true");
  });

  it("keeps the groups closed that the browser remembers as closed, and shows nothing of them", () => {
    stored(["g1", "a-group-that-is-gone"]);

    const html = render([europe, berlin], loaded);

    expect(toggle(html, "Europe")?.[1]).toBe("false");
    expect(html).not.toContain(">Website<");
    expect(html).not.toContain(">Berlin<");
    expect(html).toContain(">Loose monitor<");
  });

  it("offers to create a group", () => {
    expect(render([], { none: [monitor("m3", "Loose monitor")] })).toContain(text("monitor_groups.new_group"));
  });

  it("shows the empty state for a workspace with no monitor and no group", () => {
    expect(render([], { none: [] })).toContain(text("monitors.empty_state.title"));
  });

  it("has a menu on each group's header", () => {
    const html = render([europe, berlin], loaded);

    expect(html).toContain('aria-label="Actions for Europe"');
    expect(html).toContain('aria-label="Actions for Berlin"');
  });

  it("gives each monitor and group a handle to reorder it with", () => {
    const html = render([europe, berlin], loaded);

    for (const name of ["Europe", "Berlin", "Website", "Rack", "Loose monitor"]) {
      expect(html).toMatch(new RegExp(`<button[^>]*aria-label="Reorder ${name}"`));
    }
  });
});
