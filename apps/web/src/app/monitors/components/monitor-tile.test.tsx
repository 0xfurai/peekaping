import { describe, expect, it, vi } from "vitest";
import type { MonitorMonitorResponseDto } from "@/api";
import { renderAs, WORKSPACE_ID } from "@/test-support/render-with-me";
import MonitorTile from "./monitor-tile";

vi.mock("@/context/timezone-context", () => ({
  useTimezone: () => ({ timezone: "UTC" }),
}));

const up = {
  probe_id: "local",
  probe_name: "Local",
  online: true,
  status: 1,
  last_ping: 0,
  last_heartbeat_at: "2026-01-01T00:00:00Z",
};

function renderTile(overrides: Partial<MonitorMonitorResponseDto>) {
  const monitor = {
    id: "m1",
    name: "Shop",
    active: true,
    locations: [up],
    ...overrides,
  } as MonitorMonitorResponseDto;
  return renderAs({ instanceAdmin: false, role: "owner" }, <MonitorTile monitor={monitor} />);
}

describe("MonitorTile", () => {
  it.each([{ active: false }, { type_disabled: true }, { over_limit: true }])(
    "overrides the latest result for a paused monitor %o",
    (override) => {
      expect(renderTile(override)).toContain('aria-label="Shop, Paused"');
    }
  );

  it("marks stale results until a newer check arrives", () => {
    expect(renderTile({ stale_since: "2026-01-02T00:00:00Z" })).toContain("Shop, Up, Not checked since");
    expect(renderTile({ stale_since: "2025-12-31T00:00:00Z" })).toContain('aria-label="Shop, Up"');
  });

  it("links to the workspace monitor and stays neutral before any results", () => {
    const missing = { ...up, status: null, last_ping: null, last_heartbeat_at: null };
    const html = renderTile({ locations: [missing, { ...missing, probe_id: "remote" }] });
    expect(html).toContain(`href="/w/${WORKSPACE_ID}/monitors/m1"`);
    expect(html).toContain('aria-label="Shop, No data"');
    expect(html).toContain("bg-muted");
  });

  it("applies the location rule when one of two online probes reports Down", () => {
    const locations = [up, { ...up, probe_id: "remote", status: 0 }];
    expect(renderTile({ locations, location_rule: "any" })).toContain('aria-label="Shop, Down"');
    expect(renderTile({ locations, location_rule: "all" })).toContain('aria-label="Shop, Up"');
  });
});
