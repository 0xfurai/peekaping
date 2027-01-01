import type { InfiniteData, QueryClient } from "@tanstack/react-query";
import { Route, Routes } from "react-router-dom";
import { describe, expect, it, vi } from "vitest";
import type {
  GetMonitorsResponse,
  HeartbeatModel,
  MonitorGroupModel,
  MonitorModelLocation,
  MonitorMonitorResponseDto,
  UtilsApiResponseArrayHeartbeatModel,
} from "@/api";
import {
  getMonitorGroupsQueryKey,
  getMonitorsByIdHeartbeatsQueryKey,
  getMonitorsInfiniteQueryKey,
  getTagsQueryKey,
} from "@/api/@tanstack/react-query.gen";
import { renderAs, text, WORKSPACE_ID } from "@/test-support/render-with-me";
import MonitorTile from "./components/monitor-tile";
import { fetchedMonitorPage, needsLocationPoll, reconcileLocations, startLocationPoll } from "./location-polling";
import MonitorsPage from "./page";

// The page renders before the overview and the groups, which listen as well: the first is its own
const heartbeatHandlers: ((heartbeat: HeartbeatModel) => void)[] = [];

vi.mock("@/lib/config", () => ({ getConfig: () => ({ API_URL: "" }) }));
vi.mock("@/context/timezone-context", () => ({
  useTimezone: () => ({ timezone: "UTC", setTimezone: () => {} }),
}));
vi.mock("@/context/websocket-context", () => ({
  useWorkspaceHeartbeats: (handler: (heartbeat: HeartbeatModel) => void) => {
    heartbeatHandlers.push(handler);
  },
}));

vi.mock("@/hooks/useProbes", () => ({
  useProbes: () => ({
    hasRemoteProbe: false,
    monitorProbes: () => [],
    unsupportedProbeIds: () => [],
  }),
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

const renderMonitorsPage = (
  seed?: (queryClient: QueryClient) => void,
  path = `/w/${WORKSPACE_ID}/monitors`
) => {
  heartbeatHandlers.length = 0;
  let client!: QueryClient;
  const html = renderAs(
    { instanceAdmin: false, role: "owner" },
    <MonitorsPage />,
    path,
    (queryClient) => {
      client = queryClient;
      seed?.(queryClient);
    }
  );
  const [emitHeartbeat] = heartbeatHandlers;
  if (!emitHeartbeat) {
    throw new Error("MonitorsPage did not register a workspace heartbeat handler");
  }
  return {
    html,
    queryClient: client,
    emitHeartbeat,
  };
};

const renderTile = (item: MonitorMonitorResponseDto) =>
  renderAs({ instanceAdmin: false, role: "owner" }, <MonitorTile monitor={item} />);

describe("MonitorsPage heartbeat updates", () => {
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

describe("MonitorsPage cached lists", () => {
  it("leaves an invalidated list nobody shows to be read again", () => {
    const key = getMonitorsInfiniteQueryKey({ query: { limit: 20 } });
    const { queryClient, emitHeartbeat } = renderMonitorsPage((qc) => {
      qc.setQueryData(key, listPage([monitor()]));
      void qc.invalidateQueries({ queryKey: key });
    });
    emitHeartbeat(heartbeat({ time: T2, status: 0 }));
    expect(queryClient.getQueryState(key)?.isInvalidated).toBe(true);
  });
});

describe("MonitorsPage location polling", () => {
  const remote = location({ probe_id: "remote" });
  const multi = monitor({ locations: [location(), remote] });

  it("polls only when a loaded page has multiple locations", () => {
    expect(needsLocationPoll()).toBe(false);
    expect(needsLocationPoll(listPages([monitor()], null, []))).toBe(false);
    expect(needsLocationPoll(listPage([multi]))).toBe(true);
    expect(needsLocationPoll(listPages([monitor({ id: "other" })], [multi]))).toBe(true);
  });

  it("keeps a newer socket reading while accepting fresh liveness and page order", () => {
    const cached = listPage([monitor({
      locations: [location(), { ...remote, last_heartbeat_at: T2, last_ping: 42, status: 0 }],
    })]);
    const polled = listPages([], [monitor({
      locations: [{ ...remote, online: false }, location({ last_heartbeat_at: T3 })],
    })]);
    expect(reconcileLocations(cached, polled)).toEqual(listPages([], [monitor({
      locations: [
        { ...remote, online: false, last_heartbeat_at: T2, last_ping: 42, status: 0 },
        location({ last_heartbeat_at: T3 }),
      ],
    })]));
    const withoutRemote = listPage([monitor({
      locations: [location({ last_heartbeat_at: T4 })],
    })]);
    expect(reconcileLocations(polled, withoutRemote)).toEqual(withoutRemote);
  });

  it("keeps a heartbeat on a reused page while appending the next page", () => {
    const empty = { ...remote, status: null, last_ping: null, last_heartbeat_at: null };
    const before = listPage([monitor({ locations: [location(), empty] })]);
    const down = { ...remote, online: true, status: 0, last_ping: 42, last_heartbeat_at: T2 };
    const live = monitor({ locations: [location(), down] });
    const other = monitor({ id: "other" });
    const appended = listPages([], [other]);
    appended.pages[0] = before.pages[0];
    fetchedMonitorPage(appended.pages[1], before);
    expect(reconcileLocations(listPage([live]), appended)).toEqual(listPages([live], [other]));
  });

  it("accepts a reset unless a heartbeat arrived during the request", () => {
    const cleared = listPage([monitor({ locations: [location({
      status: null, last_ping: null, last_heartbeat_at: null,
    })] })]);
    const before = listPage([monitor()]);
    const live = listPage([monitor({ locations: [location({ last_heartbeat_at: T2 })] })]);
    fetchedMonitorPage(cleared.pages[0], before);
    expect(reconcileLocations(live, cleared)).toEqual(live);
    fetchedMonitorPage(cleared.pages[0], live);
    expect(reconcileLocations(live, cleared)).toEqual(cleared);
  });

  it("keeps a reconnect during a poll but accepts the next disconnect", () => {
    const offline = listPage([monitor({ locations: [{ ...remote, online: false }] })]);
    const reading = { ...remote, last_heartbeat_at: T2, status: 0, last_ping: 42 };
    const live = listPage([monitor({ locations: [reading] })]);
    const poll = listPage([monitor({ locations: [{ ...remote, online: false }] })]);
    fetchedMonitorPage(poll.pages[0], offline);
    expect(reconcileLocations(live, poll)).toEqual(live);
    fetchedMonitorPage(poll.pages[0], live);
    expect(reconcileLocations(live, poll)).toEqual(
      listPage([monitor({ locations: [{ ...reading, online: false }] })])
    );
  });

  it("polls on schedule despite frequent heartbeats and stops on cleanup", () => {
    vi.useFakeTimers();
    try {
      const key = getMonitorsInfiniteQueryKey({ query: { limit: 20 } });
      const { emitHeartbeat } = renderMonitorsPage((qc) => qc.setQueryData(key, listPage([multi])));
      const refetch = vi.fn();
      const stop = startLocationPoll(refetch);
      for (const time of [T2, T3, T4]) {
        vi.advanceTimersByTime(10_000);
        emitHeartbeat(heartbeat({ time }));
      }
      expect(refetch).toHaveBeenCalledWith({ cancelRefetch: false });
      stop();
      vi.advanceTimersByTime(30_000);
      expect(refetch).toHaveBeenCalledTimes(1);
    } finally {
      vi.useRealTimers();
    }
  });
});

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
