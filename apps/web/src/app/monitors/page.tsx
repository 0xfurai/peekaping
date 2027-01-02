import { useInfiniteQuery, useQueryClient } from "@tanstack/react-query";
import {
  getMonitorsByIdHeartbeatsQueryKey,
  getMonitorsInfiniteOptions,
  getTagsOptions,
} from "@/api/@tanstack/react-query.gen";
import Layout from "@/layout";
import { useNavigate } from "react-router-dom";
import {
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
import SavedMonitorViews from "./components/saved-monitor-views";
import MonitorsOverview from "./components/monitors-overview";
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

const MonitorsPage = () => {
  const navigate = useNavigate();
  const workspacePath = useWorkspacePath();
  const queryClient = useQueryClient();
  const { t } = useLocalizedTranslation();
  const { hasRemoteProbe, monitorProbes, unsupportedProbeIds } = useProbes();
  const { getParam, updateSearchParams, clearAllParams, hasParams } =
    useSearchParams();

  // Initialize state from URL parameters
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

  // Applying a view can change all filters in one render. Write them together so each
  // update doesn't replace the previous one with its own copy of the old URL.
  useEffect(() => {
    if (search !== debouncedSearch) return;
    updateSearchParams({
      search: debouncedSearch,
      active: activeFilter,
      status: statusFilter,
      type: typeFilter,
      tags: selectedTagIds.join(","),
    });
  }, [search, debouncedSearch, activeFilter, statusFilter, typeFilter, selectedTagIds, updateSearchParams]);

  // Load tags for filtering
  const { data: tagsData } = useQuery({
    ...getTagsOptions({
      query: {
        limit: 100, // Load more tags for filtering
      },
    }),
  });

  const availableTags = (tagsData?.data || []) as TagModel[];

  // While nothing filters the list it shows the monitor groups; filtered or searched, it's flat
  const grouped =
    !debouncedSearch && !selectedTagIds.length && [activeFilter, statusFilter, typeFilter].every((f) => f === "all");

  const { data, isLoading, fetchNextPage, hasNextPage, isFetchingNextPage } =
    useInfiniteQuery({
      ...getMonitorsInfiniteOptions({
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
      }),
      getNextPageParam: (lastPage, pages) => {
        const lastLength = lastPage.data?.length || 0;
        if (lastLength < 20) return undefined;
        return pages.length;
      },
      initialPageParam: 0,
      enabled: !grouped,
    });

  const allMonitors = (data?.pages.flatMap((page) => page.data || []) ||
    []) as MonitorMonitorResponseDto[];

  // No more client-side filtering needed since API now supports tag filtering
  const monitors = grouped ? [] : allMonitors;

  // Joined again after a reconnect (PP-205), and not left while the list stays mounted
  const handleHeartbeat = (newHeartbeat: HeartbeatModel) => {
    queryClient.setQueryData(
      getMonitorsByIdHeartbeatsQueryKey({
        path: {
          id: newHeartbeat.monitor_id!,
        },
        query: {
          limit: 50,
          reverse: true,
        },
      }),
      (oldData: UtilsApiResponseArrayHeartbeatModel) => {
        if (!oldData) return oldData;
        return {
          ...oldData,
          data: [...(oldData.data || []), newHeartbeat].slice(-50),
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
        {grouped && <MonitorsOverview onShowDown={() => setStatusFilter("down")} />}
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
          <SavedMonitorViews
            filters={{ search, active: activeFilter, status: statusFilter, type: typeFilter, tags: selectedTagIds }}
            onApply={(view) => {
              setSearch(view.search);
              setActiveFilter(view.active);
              setStatusFilter(view.status);
              setTypeFilter(view.type);
              setSelectedTagIds(view.tags);
            }}
          />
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
        {monitors.length > 0 && (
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
