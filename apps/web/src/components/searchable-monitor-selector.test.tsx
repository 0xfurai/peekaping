import { describe, expect, it, vi } from "vitest";
import { getMonitorGroupsQueryKey } from "@/api/@tanstack/react-query.gen";
import { renderAs, text } from "@/test-support/render-with-me";
import SearchableMonitorSelector from "./searchable-monitor-selector";

vi.mock("@/lib/config", () => ({ getConfig: () => ({ API_URL: "" }) }));

const render = (groups: unknown[]) =>
  renderAs(
    { instanceAdmin: false, role: "member" },
    <SearchableMonitorSelector value={[]} onSelect={() => {}} />,
    undefined,
    (queryClient) => queryClient.setQueryData(getMonitorGroupsQueryKey(), { data: groups })
  );

describe("SearchableMonitorSelector", () => {
  it("offers to add a group's monitors when the workspace has groups", () => {
    const html = render([{ id: "g1", name: "Europe", parent_id: "" }]);

    expect(html).toContain(`aria-label="${text("monitor_groups.add_monitors").replace("'", "&#x27;")}"`);
  });

  it("offers nothing of groups without any", () => {
    expect(render([])).not.toContain(text("monitor_groups.add_monitors").replace("'", "&#x27;"));
  });
});
