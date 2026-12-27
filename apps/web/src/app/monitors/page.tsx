import {
  type InfiniteData,
  useInfiniteQuery,
  useQueryClient,
} from "@tanstack/react-query";
import {
  getMonitorsByIdHeartbeatsQueryKey,
  getMonitorsInfiniteOptions,
  getMonitorsInfiniteQueryKey,
  getTagsOptions,
} from "@/api/@tanstack/react-query.gen";
import Layout from "@/layout";
import { useNavigate } from "react-router-dom";
import {
  type GetMonitorsResponse,
  type HeartbeatModel,
  type MonitorMonitorResponseDto,
  type UtilsApiResponseArrayHeartbeatModel,
  type TagModel,
} from "@/api";
import { useWorkspaceHeartbeats } from "@/context/websocket-context";
import { useEffect, useState, useCallback } from "react";
import { useDebounce } from "@/hooks/useDebounce";
import { useSearchParams } from "@/hooks/useSearchParams";
import { useIntersectionObserver } from "@/hooks/useIntersectionObserver";
import { ListSkeleton, SearchInput } from "@/components/list-panel";
import MonitorsOverview from "./components/monitors-overview";
import MonitorTile from "./components/monitor-tile";
import MonitorCard from "./components/monitor-card";
import GroupedMonitorList from "./components/groups/grouped-monitor-list";
import { monitorTypes } from "./monitor-types/registry";
import {
  Select,
  SelectTrigger,
  SelectValue,
  SelectContent,
  SelectItem,
} from "@/components/ui/select";
import { MonitorsEmptyState } from "./components/monitors-empty-state";
import { useLocalizedTranslation } from "@/hooks/useTranslation";
import { useQuery } from "@tanstack/react-query";
import { Badge } from "@/components/ui/badge";
import { ChevronDown, X } from "lucide-react";
import { Button } from "@/components/ui/button";
import {
  Popover,
  PopoverContent,
  PopoverTrigger,
} from "@/components/ui/popover";
import { Checkbox } from "@/components/ui/checkbox";
import { getContrastingTextColor } from "@/lib/utils";
import { useDelayedLoading } from "@/hooks/useDelayedLoading";
import { useProbes } from "@/hooks/useProbes";
import { useWorkspacePath } from "@/hooks/useWorkspacePath";
import { fetchedMonitorPage, needsLocationPoll, reconcileLocations, startLocationPoll } from "./location-polling";

const HEARTBEAT_HISTORY_LIMIT = 50;

const heartbeatIdentity = (heartbeat: HeartbeatModel): string => {
  const id = heartbeat.id?.trim();
  if (id) return `id:${id}`;
  const parsedTime = Date.parse(heartbeat.time);
  const timeKey = Number.isNaN(parsedTime) ? heartbeat.time : parsedTime;
  return `fallback:${JSON.stringify([
    heartbeat.monitor_id ?? "",
    heartbeat.probe_id ?? "",
    heartbeat.instance_id ?? "",
    timeKey,
  ])}`;
};

const compareHeartbeatTime = (a: HeartbeatModel, b: HeartbeatModel): number => {
  const aTime = Date.parse(a.time);
  const bTime = Date.parse(b.time);
  if (Number.isNaN(aTime) && Number.isNaN(bTime)) return 0;
  if (Number.isNaN(aTime)) return -1;
  if (Number.isNaN(bTime)) return 1;
  return aTime - bTime;
};

const mergeHeartbeatHistory = (
  existing: HeartbeatModel[],
  incoming: HeartbeatModel,
  limit = HEARTBEAT_HISTORY_LIMIT
): HeartbeatModel[] => {
  const seen = new Set<string>();
  const merged: HeartbeatModel[] = [];
  for (const heartbeat of [...existing, incoming]) {
    const key = heartbeatIdentity(heartbeat);
    if (seen.has(key)) continue;
    seen.add(key);
    merged.push(heartbeat);
  }
  return merged.sort(compareHeartbeatTime).slice(-limit);
};

const MonitorsPage = () => {
  const navigate = useNavigate();
  const workspacePath = useWorkspacePath();
  const queryClient = useQueryClient();
  const { t } = useLocalizedTranslation();
  const { hasRemoteProbe, monitorProbes, unsupportedProbeIds } = useProbes();
  const { getParam, updateSearchParams, clearAllParams, hasParams } =
    useSearchParams();

  // Initialize state from URL parameters
  const [tileView, setTileView] = useState(false);
  const [search, setSearch] = useState(getParam("search") || "");
  const debouncedSearch = useDebounce(search, 400);

  const [activeFilter, setActiveFilter] = useState<
    "all" | "active" | "inactive"
  >((getParam("active") as "all" | "active" | "inactive") || "all");

  const [statusFilter, setStatusFilter] = useState<
    "all" | "up" | "down" | "maintenance"
  >((getParam("status") as "all" | "up" | "down" | "maintenance") || "all");

  const [typeFilter, setTypeFilter] = useState<string>(
    getParam("type") || "all"
  );

  const [selectedTagIds, setSelectedTagIds] = useState<string[]>(
    getParam("tags")?.split(",").filter(Boolean) || []
  );

  const [tagPopoverOpen, setTagPopoverOpen] = useState(false);
  // Where the grouped list puts its buttons, so that they share the filters' line
  const [toolbar, setToolbar] = useState<HTMLElement | null>(null);

  // Update URL when search changes
  useEffect(() => {
    updateSearchParams({ search: debouncedSearch });
  }, [debouncedSearch, updateSearchParams]);

  // Update URL when active filter changes
  useEffect(() => {
    updateSearchParams({ active: activeFilter });
  }, [activeFilter, updateSearchParams]);

  // Update URL when status filter changes
  useEffect(() => {
    updateSearchParams({ status: statusFilter });
  }, [statusFilter, updateSearchParams]);

  // Update URL when type filter changes
  useEffect(() => {
    updateSearchParams({ type: typeFilter });
  }, [typeFilter, updateSearchParams]);

  // Update URL when tag selection changes
  useEffect(() => {
    updateSearchParams({
      tags: selectedTagIds.length > 0 ? selectedTagIds.join(",") : null,
    });
  }, [selectedTagIds, updateSearchParams]);

  // Load tags for filtering
  const { data: tagsData } = useQuery({
    ...getTagsOptions({
      query: {
        limit: 100, // Load more tags for filtering
      },
    }),
  });

  const availableTags = (tagsData?.data || []) as TagModel[];

  // While nothing filters the list it shows the monitor groups; filtered, searched or as tiles, it's flat
  const unfiltered =
    !debouncedSearch && !selectedTagIds.length && [activeFilter, statusFilter, typeFilter].every((f) => f === "all");
  const grouped = unfiltered && !tileView;

  const monitorOptions = getMonitorsInfiniteOptions({
    query: {
      limit: 20,
      q: debouncedSearch || undefined,
      active:
        activeFilter === "all"
          ? undefined
          : activeFilter === "active"
          ? true
          : false,
      status:
        statusFilter === "all"
          ? undefined
          : statusFilter === "up"
          ? 1
          : statusFilter === "down"
          ? 0
          : statusFilter === "maintenance"
          ? 3
          : undefined,
      tag_ids:
        selectedTagIds.length > 0 ? selectedTagIds.join(",") : undefined,
      type: typeFilter === "all" ? undefined : typeFilter,
    },
  });

  const { data, isLoading, fetchNextPage, hasNextPage, isFetchingNextPage, refetch } =
    useInfiniteQuery({
      ...monitorOptions,
      queryFn: async (context) => {
        const atStart = queryClient.getQueryData<InfiniteData<GetMonitorsResponse>>(
          context.queryKey
        );
        const fetchPage = monitorOptions.queryFn;
        if (typeof fetchPage !== "function") throw new Error("Missing monitor query");
        return fetchedMonitorPage(await fetchPage(context), atStart);
      },
      getNextPageParam: (lastPage, pages) => {
        const lastLength = lastPage.data?.length || 0;
        if (lastLength < 20) return undefined;
        return pages.length;
      },
      initialPageParam: 0,
      enabled: !grouped,
      structuralSharing: reconcileLocations,
    });

  const pollLocations = !grouped && needsLocationPoll(data);
  useEffect(() => {
    if (pollLocations) return startLocationPoll(refetch);
  }, [pollLocations, refetch]);

  const allMonitors = (data?.pages.flatMap((page) => page.data || []) ||
    []) as MonitorMonitorResponseDto[];

  // No more client-side filtering needed since API now supports tag filtering
  const monitors = grouped ? [] : allMonitors;

  // Joined again after a reconnect (PP-205), and not left while the list stays mounted
  const handleHeartbeat = (newHeartbeat: HeartbeatModel) => {
    const { monitor_id, probe_id, status, ping, time } = newHeartbeat;
    if (!monitor_id) return;

    queryClient.setQueriesData<InfiniteData<GetMonitorsResponse>>(
      {
        queryKey: getMonitorsInfiniteQueryKey(),
        // Writing to a list nobody shows would clear its invalidation, and it would open outdated
        predicate: (query) => query.isActive() || !query.state.isInvalidated,
      },
      (current) => {
        const page = current?.pages.find((page) =>
          page.data?.some((monitor) => monitor.id === monitor_id)
        );
        const monitor = page?.data?.find((item) => item.id === monitor_id);
        const location = monitor?.locations?.find(
          (item) => item.probe_id === probe_id
        );
        if (!current || !page?.data || !monitor || !location) return;
        const incomingTime = Date.parse(time);
        const currentTime = location.last_heartbeat_at
          ? Date.parse(location.last_heartbeat_at)
          : Number.NaN;
        if (
          !Number.isNaN(currentTime) &&
          (Number.isNaN(incomingTime) || incomingTime < currentTime)
        ) {
          return;
        }
        const updated = {
          ...monitor,
          locations: monitor.locations.map((probe) =>
            probe === location
              ? {
                  ...probe,
                  online: true,
                  status,
                  last_ping: ping,
                  last_heartbeat_at: time,
                }
              : probe
          ),
        };
        const data = page.data.map((item) => (item === monitor ? updated : item));
        return {
          ...current,
          pages: current.pages.map((item) =>
            item === page ? { ...page, data } : item
          ),
        };
      }
    );

    queryClient.setQueryData<UtilsApiResponseArrayHeartbeatModel>(
      getMonitorsByIdHeartbeatsQueryKey({
        path: {
          id: monitor_id,
        },
        query: {
          limit: HEARTBEAT_HISTORY_LIMIT,
          reverse: true,
        },
      }),
      (oldData) => {
        if (!oldData) return oldData;
        return {
          ...oldData,
          data: mergeHeartbeatHistory(
            oldData.data ?? [],
            newHeartbeat,
            HEARTBEAT_HISTORY_LIMIT
          ),
        };
      }
    );
  };

  useWorkspaceHeartbeats(handleHeartbeat);

  // Infinite scroll logic using the reusable hook
  const handleObserver = useCallback(
    (entries: IntersectionObserverEntry[]) => {
      const [entry] = entries;
      if (entry.isIntersecting && !grouped && hasNextPage && !isFetchingNextPage) {
        fetchNextPage();
      }
    },
    [fetchNextPage, grouped, hasNextPage, isFetchingNextPage]
  );

  const { ref: sentinelRef } =
    useIntersectionObserver<HTMLDivElement>(handleObserver);

  const handleTagToggle = (tagId: string) => {
    setSelectedTagIds((prev) =>
      prev.includes(tagId)
        ? prev.filter((id) => id !== tagId)
        : [...prev, tagId]
    );
  };

  const handleTagRemove = (tagId: string) => {
    setSelectedTagIds((prev) => prev.filter((id) => id !== tagId));
  };

  const clearAllTags = () => {
    setSelectedTagIds([]);
  };

  const clearAllFilters = () => {
    setSearch("");
    setActiveFilter("all");
    setStatusFilter("all");
    setTypeFilter("all");
    setSelectedTagIds([]);
    clearAllParams();
  };

  const selectedTags = availableTags.filter((tag) =>
    selectedTagIds.includes(tag.id!)
  );

  const delayedLoader = useDelayedLoading(isLoading, 300);
  const delayedLoaderNextPage = useDelayedLoading(isFetchingNextPage, 300);

  return (
    <Layout
      pageName={t("monitors.title")}
      onCreate={() => {
        navigate(workspacePath("/monitors/new"));
      }}
    >
      <div>
        {unfiltered && <MonitorsOverview onShowDown={() => setStatusFilter("down")} />}
        <div className="mb-5 flex flex-wrap items-center gap-2">
          <SearchInput
            id="search-monitors"
            label={t("common.search")}
            placeholder={t("monitors.filters.search_placeholder")}
            value={search}
            onChange={setSearch}
          />
          <Select value={statusFilter} onValueChange={(v) => setStatusFilter(v as "all" | "up" | "down" | "maintenance")}>
            <SelectTrigger id="status-filter" aria-label={t("monitors.filters.monitor_status")} className="w-[calc(50%-0.25rem)] sm:w-fit">
              <span className="text-muted-foreground">{t("monitors.filters.monitor_status")}</span>
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value="all">{t("common.all")}</SelectItem>
              <SelectItem value="up">{t("common.up")}</SelectItem>
              <SelectItem value="down">{t("common.down")}</SelectItem>
              <SelectItem value="maintenance">{t("common.maintenance")}</SelectItem>
            </SelectContent>
          </Select>
          <Select value={activeFilter} onValueChange={(v) => setActiveFilter(v as "all" | "active" | "inactive")}>
            <SelectTrigger id="active-filter" aria-label={t("common.active")} className="w-[calc(50%-0.25rem)] sm:w-fit">
              <span className="text-muted-foreground">{t("common.active")}</span>
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value="all">{t("common.all")}</SelectItem>
              <SelectItem value="active">{t("common.active")}</SelectItem>
              <SelectItem value="inactive">{t("common.inactive")}</SelectItem>
            </SelectContent>
          </Select>
          <Select value={typeFilter} onValueChange={setTypeFilter}>
            <SelectTrigger id="type-filter" aria-label={t("forms.labels.monitor_type")} className="w-[calc(50%-0.25rem)] sm:w-fit">
              <span className="text-muted-foreground">{t("forms.labels.monitor_type")}</span>
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value="all">{t("common.all")}</SelectItem>
              {monitorTypes.map((definition) => (
                <SelectItem key={definition.type} value={definition.type}>
                  {t(definition.labelKey)}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
          <Popover open={tagPopoverOpen} onOpenChange={setTagPopoverOpen}>
            <PopoverTrigger asChild>
              <Button variant="outline" className="w-[calc(50%-0.25rem)] justify-between px-3 font-normal text-muted-foreground sm:w-fit">
                {t("common.tags")}
                <ChevronDown className="size-4 opacity-50" aria-hidden />
              </Button>
            </PopoverTrigger>
            <PopoverContent className="w-auto p-0" align="end">
                  <div className="max-h-60 overflow-y-auto">
                    <div className="">
                      {availableTags.map((tag) => (
                        <div
                          key={tag.id}
                          className="flex items-center space-x-2 p-2 hover:bg-accent hover:text-accent-foreground rounded-sm cursor-pointer"
                          onClick={() => handleTagToggle(tag.id!)}
                        >
                          <Checkbox
                            checked={selectedTagIds.includes(tag.id!)}
                            onChange={() => handleTagToggle(tag.id!)}
                          />
                          <Badge
                            variant="secondary"
                            className="text-xs"
                            style={{
                              backgroundColor: tag.color,
                              color: getContrastingTextColor(tag.color!),
                            }}
                          >
                            {tag.name}
                          </Badge>
                        </div>
                      ))}
                      {availableTags.length === 0 && (
                        <div className="text-center text-muted-foreground text-sm p-4">
                          {t("common.no_tags_available")}
                        </div>
                      )}
                    </div>
                  </div>
                </PopoverContent>
              </Popover>
          <Button
            variant={tileView ? "default" : "outline"}
            aria-pressed={tileView}
            onClick={() => setTileView((enabled) => !enabled)}
          >
            {t("monitors.tile_view")}
          </Button>
          {hasParams() && (
            <Button variant="ghost" onClick={clearAllFilters}>
              {t("common.clear_all_filters")}
            </Button>
          )}
          <div ref={setToolbar} className="flex gap-2 empty:hidden" />
        </div>

        {/* Show selected tags */}
        {selectedTags.length > 0 && (
          <div className="mb-4 flex flex-wrap gap-2">
            <span className="text-sm text-muted-foreground">
              {t("monitors.filtering_by_tags")}:
            </span>
            {selectedTags.map((tag) => (
              <Badge
                key={tag.id}
                variant="secondary"
                className="flex items-center gap-1"
                style={{
                  backgroundColor: tag.color,
                  color: getContrastingTextColor(tag.color!),
                }}
              >
                {tag.name}
                <div role="button" onClick={() => handleTagRemove(tag.id!)}>
                  <X className="h-3 w-3 cursor-pointer" />
                </div>
              </Badge>
            ))}
            <Button
              variant="ghost"
              size="sm"
              onClick={clearAllTags}
              className="h-6 text-xs cursor-pointer"
            >
              {t("common.clear_all")}
            </Button>
          </div>
        )}

        {/* Monitors list */}
        {monitors.length === 0 && delayedLoader && (
          <ListSkeleton rows={7} />
        )}

        {grouped && <GroupedMonitorList toolbar={toolbar} />}

        {/* No monitors state */}
        {!grouped && monitors.length === 0 && !isLoading && (
          <MonitorsEmptyState />
        )}

        {/* Monitors list */}
        {tileView && monitors.length > 0 && (
          <div className="grid grid-cols-[repeat(auto-fill,3rem)] gap-2">
            {monitors.map((monitor) => (
              <MonitorTile key={monitor.id} monitor={monitor} />
            ))}
          </div>
        )}
        {!tileView && monitors.length > 0 && (
          <div className="overflow-hidden rounded-2xl border bg-card shadow-panel [&>[data-testid=monitor-card]:first-child]:border-t-0">
          {monitors.map((monitor) => (
            <MonitorCard
              key={monitor.id}
              monitor={monitor}
              probes={hasRemoteProbe ? monitorProbes(monitor.probe_ids) : undefined}
              unsupportedProbeIds={hasRemoteProbe ? unsupportedProbeIds(monitor) : undefined}
            />
          ))}
          </div>
        )}

        {/* Sentinel for infinite scroll */}
        <div ref={sentinelRef} style={{ height: 1 }} />
        {delayedLoaderNextPage && (
          <ListSkeleton rows={3} />
        )}
      </div>
    </Layout>
  );
};

export default MonitorsPage;
