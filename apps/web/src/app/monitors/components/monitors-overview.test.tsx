import { describe, expect, it, vi } from "vitest";
import type { MonitorMonitorResponseDto } from "@/api";
import { getMonitorsQueryKey } from "@/api/@tanstack/react-query.gen";
import { renderAs, text } from "@/test-support/render-with-me";
import MonitorsOverview from "./monitors-overview";

vi.mock("@/context/websocket-context", () => ({
  useWorkspaceHeartbeats: () => {},
}));

const monitors = (count: number) =>
  Array.from({ length: count }, (_, i) => ({ id: `m${i}` }) as MonitorMonitorResponseDto);

const renderOverview = (down?: number, up?: number) =>
  renderAs({ instanceAdmin: false, role: "owner" }, <MonitorsOverview onShowDown={() => {}} />, undefined, (queryClient) => {
    if (down !== undefined)
      queryClient.setQueryData(getMonitorsQueryKey({ query: { status: 0, active: true, limit: 20 } }), {
        data: monitors(down),
      });
    if (up !== undefined)
      queryClient.setQueryData(getMonitorsQueryKey({ query: { status: 1, active: true, limit: 1 } }), {
        data: monitors(up),
      });
  });

const downText = (number: string) => text("monitors.overview.down").replace("{{number}}", number);

describe("MonitorsOverview", () => {
  it("says that no monitor is down", () => {
    const html = renderOverview(0, 1);
    expect(html).toContain(text("monitors.overview.none_down"));
    expect(html).not.toContain("<button");
  });

  it("counts the monitors that are down, on a button", () => {
    const html = renderOverview(2, 1);
    expect(html).toContain("<button");
    expect(html).toContain(downText("2"));
    expect(html).not.toContain(text("monitors.overview.none_down"));
  });

  it("doesn't pass off the most it counts as the exact number", () => {
    expect(renderOverview(20, 1)).toContain(downText("20+"));
  });

  it("is still a count when every monitor is down", () => {
    expect(renderOverview(3, 0)).toContain(downText("3"));
  });

  it("claims nothing before any monitor was checked, or before the answers are in", () => {
    expect(renderOverview(0, 0)).toBe("");
    expect(renderOverview(0)).toBe("");
    expect(renderOverview(undefined, 1)).toBe("");
  });
});
