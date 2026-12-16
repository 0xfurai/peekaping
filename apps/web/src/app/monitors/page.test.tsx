import type { InfiniteData, Query, QueryClient } from "@tanstack/react-query";
import { beforeEach, describe, expect, it, vi } from "vitest";
import type {
  GetMonitorsResponse,
  HeartbeatModel,
  MonitorModelLocation,
  MonitorMonitorResponseDto,
  UtilsApiResponseArrayHeartbeatModel,
} from "@/api";
import {
  getMonitorsByIdHeartbeatsQueryKey,
  getMonitorsInfiniteQueryKey,
  getTagsQueryKey,
} from "@/api/@tanstack/react-query.gen";
import { renderAs, text, WORKSPACE_ID } from "@/test-support/render-with-me";
import MonitorTile from "./components/monitor-tile";
import MonitorsPage from "./page";

let capturedHeartbeatHandler: ((heartbeat: HeartbeatModel) => void) | undefined;

vi.mock("@/context/timezone-context", () => ({
  useTimezone: () => ({ timezone: "UTC", setTimezone: () => {} }),
}));
vi.mock("@/context/websocket-context", () => ({
  useWorkspaceHeartbeats: (handler: (heartbeat: HeartbeatModel) => void) => {
    capturedHeartbeatHandler = handler;
  },
}));

const MONITOR_ID = "m1";
const T1 = "2026-01-01T00:01:00Z";
const T2 = "2026-01-01T00:02:00Z";
const T3 = "2026-01-01T00:03:00Z";
const T4 = "2026-01-01T00:04:00Z";

const location = (
  over: Partial<MonitorModelLocation> = {}
): MonitorModelLocation => ({
  probe_id: "local",
  probe_name: "Local",
  online: true,
  status: 1,
  last_ping: 10,
  last_heartbeat_at: T1,
  ...over,
});

const monitor = (
  over: Partial<MonitorMonitorResponseDto> = {}
): MonitorMonitorResponseDto =>
  ({
    id: MONITOR_ID,
    name: "Shop",
    type: "http",
    interval: 60,
    timeout: 16,
    active: true,
    type_disabled: false,
    over_limit: false,
    config: "{}",
    probe_ids: ["local"],
    locations: [location()],
    location_rule: "any",
    location_threshold: null,
    notification_ids: [],
    tag_ids: [],
    ...over,
  }) as MonitorMonitorResponseDto;

const heartbeat = (over: Partial<HeartbeatModel> = {}): HeartbeatModel => ({
  id: "hb-1",
  monitor_id: MONITOR_ID,
  probe_id: "local",
  instance_id: null,
  status: 1,
  ping: 10,
  msg: "",
  time: T1,
  end_time: T1,
  duration: 0,
  down_count: 0,
  retries: 0,
  important: false,
  notified: false,
  ...over,
});

const heartbeatsKey = (id = MONITOR_ID) =>
  getMonitorsByIdHeartbeatsQueryKey({
    path: { id },
    query: { limit: 50, reverse: true },
  });

const listPage = (
  monitors: MonitorMonitorResponseDto[]
): InfiniteData<GetMonitorsResponse> => ({
  pageParams: [0],
  pages: [{ data: monitors, message: "ok" }],
});

const listPages = (
  ...pages: Array<MonitorMonitorResponseDto[] | null>
): InfiniteData<GetMonitorsResponse> => ({
  pageParams: pages.map((_, index) => index),
  pages: pages.map((data) => ({ data, message: "ok" })),
});

const isMonitorsListQueryKey = (queryKey: readonly unknown[] | undefined) => {
  const first = queryKey?.[0] as
    | { _id?: string; _infinite?: boolean }
    | undefined;
  return first?._id === "getMonitors" && first?._infinite === true;
};

type ListRefetchInterval =
  | false
  | number
  | ((
      query: Query<InfiniteData<GetMonitorsResponse>>
    ) => false | number | undefined)
  | undefined;

const renderMonitorsPage = (
  seed?: (queryClient: QueryClient) => void,
  path = `/w/${WORKSPACE_ID}/monitors`
) => {
  let client!: QueryClient;
  let capturedRefetchInterval: ListRefetchInterval;
  let restoreSpy: (() => void) | undefined;
  let html: string;
  try {
    html = renderAs(
      { instanceAdmin: false, role: "owner" },
      <MonitorsPage />,
      path,
      (queryClient) => {
        client = queryClient;
        seed?.(queryClient);
        const originalDefaultQueryOptions =
          queryClient.defaultQueryOptions.bind(queryClient);
        const spy = vi
          .spyOn(queryClient, "defaultQueryOptions")
          .mockImplementation((options) => {
            const defaulted = originalDefaultQueryOptions(options);
            if (isMonitorsListQueryKey(defaulted.queryKey)) {
              capturedRefetchInterval =
                defaulted.refetchInterval as ListRefetchInterval;
            }
            return defaulted;
          });
        restoreSpy = () => spy.mockRestore();
      }
    );
  } finally {
    restoreSpy?.();
  }
  if (!capturedHeartbeatHandler) {
    throw new Error("MonitorsPage did not register a workspace heartbeat handler");
  }
  const evaluateRefetchInterval = (
    queryKey = getMonitorsInfiniteQueryKey({ query: { limit: 20 } })
  ) => {
    if (typeof capturedRefetchInterval !== "function") {
      return capturedRefetchInterval;
    }
    const query = client.getQueryCache().find({ queryKey });
    if (!query) {
      throw new Error("Monitors list query was not registered in QueryCache");
    }
    return capturedRefetchInterval(
      query as unknown as Query<InfiniteData<GetMonitorsResponse>>
    );
  };
  return {
    html,
    queryClient: client,
    emitHeartbeat: capturedHeartbeatHandler,
    evaluateRefetchInterval,
  };
};

const renderTile = (item: MonitorMonitorResponseDto) =>
  renderAs({ instanceAdmin: false, role: "owner" }, <MonitorTile monitor={item} />);

describe("MonitorsPage heartbeat updates", () => {
  beforeEach(() => {
    capturedHeartbeatHandler = undefined;
  });

  it("keeps the location timestamp guard at T3 while merging late T2 into T1 history", () => {
    const listKey = getMonitorsInfiniteQueryKey({ query: { limit: 20 } });
    const { queryClient, emitHeartbeat } = renderMonitorsPage((qc) => {
      qc.setQueryData(
        listKey,
        listPage([
          monitor({
            locations: [
              location({
                probe_id: "local",
                status: 1,
                last_ping: 30,
                last_heartbeat_at: T3,
              }),
            ],
          }),
        ])
      );
      qc.setQueryData<UtilsApiResponseArrayHeartbeatModel>(heartbeatsKey(), {
        data: [heartbeat({ id: "hb-1", time: T1, status: 1, ping: 10 })],
        message: "ok",
      });
    });

    emitHeartbeat(
      heartbeat({ id: "hb-2", time: T2, status: 0, ping: 20 })
    );

    const updatedList =
      queryClient.getQueryData<InfiniteData<GetMonitorsResponse>>(listKey);
    expect(updatedList?.pages[0].data?.[0].locations[0]).toMatchObject({
      probe_id: "local",
      status: 1,
      last_ping: 30,
      last_heartbeat_at: T3,
    });

    const updatedHistory =
      queryClient.getQueryData<UtilsApiResponseArrayHeartbeatModel>(
        heartbeatsKey()
      );
    expect(updatedHistory?.data?.map((item) => item.id)).toEqual([
      "hb-1",
      "hb-2",
    ]);
    expect(updatedHistory?.data?.map((item) => item.time)).toEqual([T1, T2]);
  });

  it("orders delayed heartbeats chronologically inside existing history without regressing the latest entry", () => {
    const listKey = getMonitorsInfiniteQueryKey({ query: { limit: 20 } });
    const { queryClient, emitHeartbeat } = renderMonitorsPage((qc) => {
      qc.setQueryData(
        listKey,
        listPage([
          monitor({
            locations: [location({ status: 1, last_ping: 30, last_heartbeat_at: T3 })],
          }),
        ])
      );
      qc.setQueryData<UtilsApiResponseArrayHeartbeatModel>(heartbeatsKey(), {
        data: [
          heartbeat({ id: "hb-1", time: T1, status: 1 }),
          heartbeat({ id: "hb-3", time: T3, status: 1 }),
        ],
        message: "ok",
      });
    });

    emitHeartbeat(heartbeat({ id: "hb-2", time: T2, status: 0 }));

    const updatedHistory =
      queryClient.getQueryData<UtilsApiResponseArrayHeartbeatModel>(
        heartbeatsKey()
      );
    expect(updatedHistory?.data?.map((item) => item.id)).toEqual([
      "hb-1",
      "hb-2",
      "hb-3",
    ]);
    expect(updatedHistory?.data?.at(-1)?.time).toBe(T3);
  });

  it("deduplicates repeated heartbeats by id without collapsing separate probes at the same timestamp", () => {
    const { queryClient, emitHeartbeat } = renderMonitorsPage((qc) => {
      qc.setQueryData<UtilsApiResponseArrayHeartbeatModel>(heartbeatsKey(), {
        data: [
          heartbeat({ id: "hb-1", probe_id: "local", time: T1 }),
          heartbeat({ id: "hb-2-local", probe_id: "local", time: T2 }),
        ],
        message: "ok",
      });
    });

    // Duplicate of existing id is ignored
    emitHeartbeat(
      heartbeat({
        id: "hb-2-local",
        probe_id: "local",
        time: "2026-01-01T00:02:00.000Z",
        status: 0,
      })
    );
    // Separate probe at the exact same timestamp is preserved
    emitHeartbeat(
      heartbeat({
        id: "hb-2-remote",
        probe_id: "remote",
        time: T2,
        status: 0,
      })
    );

    const updatedHistory =
      queryClient.getQueryData<UtilsApiResponseArrayHeartbeatModel>(
        heartbeatsKey()
      );
    expect(updatedHistory?.data?.map((item) => [item.id, item.probe_id])).toEqual([
      ["hb-1", "local"],
      ["hb-2-local", "local"],
      ["hb-2-remote", "remote"],
    ]);
  });

  it("deduplicates id-less heartbeats by probe/instance/time fallback without collapsing separate probes", () => {
    const { queryClient, emitHeartbeat } = renderMonitorsPage((qc) => {
      qc.setQueryData<UtilsApiResponseArrayHeartbeatModel>(heartbeatsKey(), {
        data: [heartbeat({ id: "", probe_id: "local", time: T2 })],
        message: "ok",
      });
    });

    // Same probe & equivalent timestamp without id -> deduplicated
    emitHeartbeat(
      heartbeat({
        id: "",
        probe_id: "local",
        time: "2026-01-01T00:02:00.000Z",
      })
    );
    // Different probe at the same timestamp without id -> kept
    emitHeartbeat(
      heartbeat({
        id: "",
        probe_id: "remote",
        time: T2,
      })
    );

    const updatedHistory =
      queryClient.getQueryData<UtilsApiResponseArrayHeartbeatModel>(
        heartbeatsKey()
      );
    expect(updatedHistory?.data?.map((item) => item.probe_id)).toEqual([
      "local",
      "remote",
    ]);
  });

  it("caps merged history to the newest 50 heartbeats across late, newer, and duplicate events", () => {
    const minute = (n: number) =>
      new Date(Date.UTC(2026, 0, 1, 0, n, 0)).toISOString();
    const initial = Array.from({ length: 50 }, (_, index) =>
      heartbeat({ id: `hb-${index + 1}`, time: minute(index + 1) })
    );
    const listKey = getMonitorsInfiniteQueryKey({ query: { limit: 20 } });

    const { queryClient, emitHeartbeat } = renderMonitorsPage((qc) => {
      qc.setQueryData(
        listKey,
        listPage([
          monitor({
            locations: [location({ last_heartbeat_at: minute(50), status: 1 })],
          }),
        ])
      );
      qc.setQueryData<UtilsApiResponseArrayHeartbeatModel>(heartbeatsKey(), {
        data: initial,
        message: "ok",
      });
    });

    // Duplicate at the cap must not evict the oldest entry
    emitHeartbeat(heartbeat({ id: "hb-50", time: minute(50) }));
    let data =
      queryClient.getQueryData<UtilsApiResponseArrayHeartbeatModel>(
        heartbeatsKey()
      )?.data ?? [];
    expect(data).toHaveLength(50);
    expect(data[0].id).toBe("hb-1");
    expect(data[49].id).toBe("hb-50");

    // Newer heartbeat evicts the oldest
    emitHeartbeat(heartbeat({ id: "hb-51", time: minute(51) }));
    data =
      queryClient.getQueryData<UtilsApiResponseArrayHeartbeatModel>(
        heartbeatsKey()
      )?.data ?? [];
    expect(data).toHaveLength(50);
    expect(data[0].id).toBe("hb-2");
    expect(data[49].id).toBe("hb-51");

    // Delayed heartbeat in the middle is inserted chronologically and keeps the newest 50
    const midTime = new Date(Date.UTC(2026, 0, 1, 0, 25, 30)).toISOString();
    emitHeartbeat(heartbeat({ id: "hb-25-5", time: midTime, status: 0 }));
    data =
      queryClient.getQueryData<UtilsApiResponseArrayHeartbeatModel>(
        heartbeatsKey()
      )?.data ?? [];
    expect(data).toHaveLength(50);
    expect(data[0].id).toBe("hb-3");
    expect(data[49].id).toBe("hb-51");
    const midIndex = data.findIndex((item) => item.id === "hb-25-5");
    expect(midIndex).toBeGreaterThan(0);
    expect(data[midIndex - 1].id).toBe("hb-25");
    expect(data[midIndex + 1].id).toBe("hb-26");

    // Monitor list stays guarded at minute(51)
    const updatedList =
      queryClient.getQueryData<InfiniteData<GetMonitorsResponse>>(listKey);
    expect(updatedList?.pages[0].data?.[0].locations[0].last_heartbeat_at).toBe(
      minute(51)
    );

    // Heartbeat older than all 50 cached entries is dropped by the newest-50 cap
    emitHeartbeat(heartbeat({ id: "hb-0", time: minute(0) }));
    data =
      queryClient.getQueryData<UtilsApiResponseArrayHeartbeatModel>(
        heartbeatsKey()
      )?.data ?? [];
    expect(data).toHaveLength(50);
    expect(data.some((item) => item.id === "hb-0")).toBe(false);
    expect(data[0].id).toBe("hb-3");
    expect(data[49].id).toBe("hb-51");
  });

  it("does not fabricate history when none is cached yet", () => {
    const listKey = getMonitorsInfiniteQueryKey({ query: { limit: 20 } });
    const { queryClient, emitHeartbeat } = renderMonitorsPage((qc) => {
      qc.setQueryData(
        listKey,
        listPage([
          monitor({
            locations: [location({ last_heartbeat_at: T1, status: 1 })],
          }),
        ])
      );
    });

    emitHeartbeat(heartbeat({ id: "hb-2", time: T2, status: 0, ping: 42 }));

    const updatedList =
      queryClient.getQueryData<InfiniteData<GetMonitorsResponse>>(listKey);
    expect(updatedList?.pages[0].data?.[0].locations[0]).toMatchObject({
      status: 0,
      last_ping: 42,
      last_heartbeat_at: T2,
    });
    expect(queryClient.getQueryData(heartbeatsKey())).toBeUndefined();
  });

  it("applies the location guard independently across filtered monitor queries and preserves page filters", () => {
    const unfilteredKey = getMonitorsInfiniteQueryKey({ query: { limit: 20 } });
    const filteredKey = getMonitorsInfiniteQueryKey({
      query: { limit: 20, q: "Shop", active: true, status: 1, tag_ids: "tag-1" },
    });
    const otherKey = getMonitorsInfiniteQueryKey({
      query: { limit: 20, status: 0 },
    });

    const { html, queryClient, emitHeartbeat } = renderMonitorsPage(
      (qc) => {
        qc.setQueryData(getTagsQueryKey({ query: { limit: 100 } }), {
          data: [{ id: "tag-1", name: "Prod", color: "#22c55e" }],
          message: "ok",
        });
        qc.setQueryData(
          unfilteredKey,
          listPage([
            monitor({
              locations: [
                location({ status: 1, last_ping: 30, last_heartbeat_at: T3 }),
              ],
            }),
          ])
        );
        qc.setQueryData(
          filteredKey,
          listPage([
            monitor({
              locations: [
                location({ status: 1, last_ping: 10, last_heartbeat_at: T1 }),
              ],
            }),
          ])
        );
        qc.setQueryData(
          otherKey,
          listPage([monitor({ id: "m2", name: "Other" })])
        );
        qc.setQueryData<UtilsApiResponseArrayHeartbeatModel>(heartbeatsKey(), {
          data: [heartbeat({ id: "hb-1", time: T1 })],
          message: "ok",
        });
      },
      `/w/${WORKSPACE_ID}/monitors?search=Shop&active=active&status=up&tags=tag-1`
    );

    // Filter controls and selected tag state remain rendered from URL params
    expect(html).toContain('value="Shop"');
    expect(html).toContain(text("common.clear_all_filters"));
    expect(html).toContain("Prod");

    // Late T2 is guarded on unfiltered (T3) but advances filtered (T1 -> T2) and merges history
    emitHeartbeat(heartbeat({ id: "hb-2", time: T2, status: 0, ping: 25 }));
    expect(
      queryClient.getQueryData<InfiniteData<GetMonitorsResponse>>(unfilteredKey)
        ?.pages[0].data?.[0].locations[0].last_heartbeat_at
    ).toBe(T3);
    expect(
      queryClient.getQueryData<InfiniteData<GetMonitorsResponse>>(filteredKey)
        ?.pages[0].data?.[0].locations[0]
    ).toMatchObject({ status: 0, last_ping: 25, last_heartbeat_at: T2 });
    expect(
      queryClient.getQueryData<InfiniteData<GetMonitorsResponse>>(otherKey)
        ?.pages[0].data?.[0].id
    ).toBe("m2");

    // Newer T4 advances both queries containing m1
    emitHeartbeat(heartbeat({ id: "hb-4", time: T4, status: 1, ping: 15 }));
    expect(
      queryClient.getQueryData<InfiniteData<GetMonitorsResponse>>(unfilteredKey)
        ?.pages[0].data?.[0].locations[0].last_heartbeat_at
    ).toBe(T4);
    expect(
      queryClient.getQueryData<InfiniteData<GetMonitorsResponse>>(filteredKey)
        ?.pages[0].data?.[0].locations[0].last_heartbeat_at
    ).toBe(T4);
    expect(
      queryClient
        .getQueryData<UtilsApiResponseArrayHeartbeatModel>(heartbeatsKey())
        ?.data?.map((item) => item.id)
    ).toEqual(["hb-1", "hb-2", "hb-4"]);
  });

  it("marks a reconnected offline probe online on a Down heartbeat under the any rule while preserving the timestamp guard", () => {
    const listKey = getMonitorsInfiniteQueryKey({ query: { limit: 20 } });
    const initialMonitor = monitor({
      probe_ids: ["local", "remote"],
      location_rule: "any",
      locations: [
        location({
          probe_id: "local",
          probe_name: "Local",
          online: true,
          status: 1,
          last_ping: 10,
          last_heartbeat_at: T2,
        }),
        location({
          probe_id: "remote",
          probe_name: "Frankfurt",
          online: false,
          status: 1,
          last_ping: 12,
          last_heartbeat_at: T2,
        }),
      ],
    });

    const { queryClient, emitHeartbeat } = renderMonitorsPage((qc) => {
      qc.setQueryData(listKey, listPage([initialMonitor]));
      qc.setQueryData<UtilsApiResponseArrayHeartbeatModel>(heartbeatsKey(), {
        data: [
          heartbeat({
            id: "hb-remote-2",
            probe_id: "remote",
            time: T2,
            status: 1,
            ping: 12,
          }),
        ],
        message: "ok",
      });
    });

    expect(renderTile(initialMonitor)).toContain('aria-label="Shop, Up"');

    // A stale Down heartbeat from before the probe went offline stays guarded and keeps online: false,
    // while still merging into heartbeat history independently.
    emitHeartbeat(
      heartbeat({
        id: "hb-remote-1",
        probe_id: "remote",
        time: T1,
        status: 0,
        ping: 40,
      })
    );
    const afterStale =
      queryClient.getQueryData<InfiniteData<GetMonitorsResponse>>(listKey)
        ?.pages[0].data?.[0];
    expect(afterStale?.locations[1]).toMatchObject({
      probe_id: "remote",
      online: false,
      status: 1,
      last_ping: 12,
      last_heartbeat_at: T2,
    });
    expect(renderTile(afterStale!)).toContain('aria-label="Shop, Up"');
    expect(
      queryClient
        .getQueryData<UtilsApiResponseArrayHeartbeatModel>(heartbeatsKey())
        ?.data?.map((item) => item.id)
    ).toEqual(["hb-remote-1", "hb-remote-2"]);

    // Once the probe reconnects and sends a newer Down heartbeat, online flips to true and the tile turns Down under "any".
    emitHeartbeat(
      heartbeat({
        id: "hb-remote-3",
        probe_id: "remote",
        time: T3,
        status: 0,
        ping: 25,
      })
    );
    const afterReconnect =
      queryClient.getQueryData<InfiniteData<GetMonitorsResponse>>(listKey)
        ?.pages[0].data?.[0];
    expect(afterReconnect?.locations[1]).toMatchObject({
      probe_id: "remote",
      online: true,
      status: 0,
      last_ping: 25,
      last_heartbeat_at: T3,
    });
    expect(renderTile(afterReconnect!)).toContain('aria-label="Shop, Down"');
    expect(
      queryClient
        .getQueryData<UtilsApiResponseArrayHeartbeatModel>(heartbeatsKey())
        ?.data?.map((item) => item.id)
    ).toEqual(["hb-remote-1", "hb-remote-2", "hb-remote-3"]);
  });
});

describe("MonitorsPage location polling", () => {
  beforeEach(() => {
    capturedHeartbeatHandler = undefined;
  });

  it("disables polling when data is absent or no loaded monitor has multiple locations", () => {
    const listKey = getMonitorsInfiniteQueryKey({ query: { limit: 20 } });
    const { queryClient, evaluateRefetchInterval } = renderMonitorsPage();

    expect(evaluateRefetchInterval(listKey)).toBe(false);

    queryClient.setQueryData(
      listKey,
      listPages(
        [
          monitor({ id: "m1", locations: [] }),
          monitor({ id: "m2", locations: [location({ probe_id: "local" })] }),
        ],
        null,
        []
      )
    );
    expect(evaluateRefetchInterval(listKey)).toBe(false);
  });

  it("polls every 30s when any monitor on the first or a later loaded page has multiple locations", () => {
    const listKey = getMonitorsInfiniteQueryKey({ query: { limit: 20 } });
    const singleProbeMonitor = monitor({
      id: "m1",
      locations: [location({ probe_id: "local" })],
    });
    const multiLocationMonitor = monitor({
      id: "m2",
      probe_ids: ["local", "remote"],
      locations: [
        location({ probe_id: "local", probe_name: "Local" }),
        location({ probe_id: "remote", probe_name: "Frankfurt" }),
      ],
    });

    const { queryClient, evaluateRefetchInterval } = renderMonitorsPage((qc) => {
      qc.setQueryData(listKey, listPage([singleProbeMonitor]));
    });

    expect(evaluateRefetchInterval(listKey)).toBe(false);

    // Loading a later page that contains a multi-location monitor turns on 30s polling
    queryClient.setQueryData(
      listKey,
      listPages([singleProbeMonitor], [multiLocationMonitor])
    );
    expect(evaluateRefetchInterval(listKey)).toBe(30 * 1000);

    // First page containing a multi-location monitor also polls every 30s
    queryClient.setQueryData(listKey, listPage([multiLocationMonitor]));
    expect(evaluateRefetchInterval(listKey)).toBe(30 * 1000);
  });
});
