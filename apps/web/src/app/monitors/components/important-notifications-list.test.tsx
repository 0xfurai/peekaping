import { describe, expect, it, vi } from "vitest";
import { getMonitorsByIdHeartbeatsInfiniteQueryKey } from "@/api/@tanstack/react-query.gen";
import { renderAs, text } from "@/test-support/render-with-me";
import ImportantNotificationsList from "./important-notifications-list";

vi.mock("@/context/timezone-context", () => ({
  useTimezone: () => ({ timezone: "UTC", setTimezone: () => {} }),
}));

const important = { id: "1", status: 0, msg: "connection refused" };
const retry = { id: "2", status: 2, msg: "503 - Service Unavailable" };
const routine = { id: "3", status: 1, msg: "200 - OK" };

const list = (showAll: boolean) =>
  renderAs(
    { instanceAdmin: false, role: "member" },
    <ImportantNotificationsList monitorId="m1" showAll={showAll} onShowAllChange={() => {}} />,
    undefined,
    (queryClient) => {
      const seed = (query: { important?: boolean; limit: number }, pages: object[][]) =>
        queryClient.setQueryData(
          getMonitorsByIdHeartbeatsInfiniteQueryKey({ path: { id: "m1" }, query }),
          { pageParams: pages.map((_, i) => i), pages: pages.map((data) => ({ data })) }
        );
      seed({ important: true, limit: 20 }, [[important]]);
      seed({ limit: 20 }, [[routine, retry], [retry, important]]);
    }
  );

describe("the monitor page's list of heartbeats", () => {
  it("lists only the important ones while the switch is off", () => {
    const html = list(false);

    expect(html).toContain(text("notifications.important"));
    expect(html).toContain('aria-checked="false"');
    expect(html).toContain(important.msg);
    expect(html).not.toContain(routine.msg);
  });

  it("lists every check with its message while the switch is on, each once", () => {
    const html = list(true);

    expect(html).not.toContain(text("notifications.important"));
    expect(html).toContain('aria-checked="true"');
    for (const { msg } of [routine, retry, important]) expect(html.split(msg)).toHaveLength(2);
    expect(html).toContain(text("monitors.view.status.pending"));
  });
});
