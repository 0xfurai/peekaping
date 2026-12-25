import { getMonitors, type TagModel } from "@/api";
import { getMonitorsInfiniteOptions, getTagsOptions } from "@/api/@tanstack/react-query.gen";
import { SearchableMultiSelect, type Option } from "./searchable-multi-select";
import { useInfiniteQuery, useQuery } from "@tanstack/react-query";
import { useEffect, useMemo, useRef, useState } from "react";
import { useDebounce } from "@/hooks/useDebounce";
import { useLocalizedTranslation } from "@/hooks/useTranslation";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { commonMutationErrorHandler } from "@/lib/utils";
import { addMonitors, readMonitorsWithTag } from "./monitors-by-tag";
import { readMonitorsInGroup } from "./monitors-by-group";
import { useMonitorGroups } from "@/app/monitors/components/groups/queries";
import { groupOptions } from "@/app/monitors/components/groups/tree";

const INITIAL_LOAD_SIZE = 20;

const SearchableMonitorSelector = ({
  value,
  onSelect,
  onAddingChange,
  onAddAll,
  hideSelected,
  bulk = true,
}: {
  value: Option[];
  onSelect: (value: Option[]) => void;
  // Told when a tag's or group's monitors start and finish loading, so the form can hold its save
  // until then
  onAddingChange?: (adding: boolean) => void;
  // Takes a tag's or group's monitors in place of onSelect, for a caller that says itself which to add
  onAddAll?: (found: Option[]) => void;
  // For a caller that lists the selected monitors itself
  hideSelected?: boolean;
  // Whether to offer a tag's and a group's monitors at once
  bulk?: boolean;
}) => {
  const [searchQuery, setSearchQuery] = useState("");
  const debouncedSearch = useDebounce(searchQuery, 300);
  const { t } = useLocalizedTranslation();

  // Fetch monitors using TanStack Query Infinite
  const {
    data: monitorsData,
    isLoading,
    isFetchingNextPage,
    fetchNextPage,
    hasNextPage,
  } = useInfiniteQuery({
    ...getMonitorsInfiniteOptions({
      query: {
        limit: INITIAL_LOAD_SIZE,
        q: debouncedSearch || undefined,
      },
    }),
    getNextPageParam: (lastPage, pages) => {
      const lastLength = lastPage.data?.length || 0;
      if (lastLength < INITIAL_LOAD_SIZE) return undefined;
      return pages.length;
    },
    initialPageParam: 0,
  });

  // Transform monitors data into options array
  const allMonitors = useMemo(
    () =>
      monitorsData?.pages
        ?.flatMap((page) => page.data || [])
        ?.filter((monitor) => Boolean(monitor.id))
        ?.map((monitor) => ({
          label: monitor.name || t("common.unnamed_monitor"),
          value: monitor.id || "",
        })) || [],
    [monitorsData, t]
  );

  // Handle selection changes
  const handleSelect = (newSelection: Option[]) => {
    onSelect(newSelection);
  };

  // The tags, to add every monitor with one at once (#284)
  const { data: tagsData } = useQuery({
    ...getTagsOptions({ query: { limit: 100 } }),
  });
  const tags = ((tagsData?.data || []) as TagModel[]).filter((tag) => Boolean(tag.id));
  // The groups, to add every monitor in one, as it holds them now
  const { data: groupsData, refetch: refetchGroups } = useMonitorGroups();
  const groups = groupsData?.data ?? [];
  const [adding, setAdding] = useState(false);
  // The selection as it is when the monitors arrive: it can change while they load
  const latestValue = useRef(value);
  useEffect(() => {
    latestValue.current = value;
  }, [value]);

  const addAll = async (read: () => Promise<Option[]>, failed: string) => {
    setAdding(true);
    onAddingChange?.(true);
    try {
      const found = await read();
      if (onAddAll) onAddAll(found);
      else onSelect(addMonitors(latestValue.current, found));
    } catch (error) {
      commonMutationErrorHandler(failed)(error);
    } finally {
      setAdding(false);
      onAddingChange?.(false);
    }
  };

  const fetchMonitors = async (query: { page: number; limit: number; tag_ids?: string; group_id?: string }) =>
    (await getMonitors({ query, throwOnError: true })).data.data ?? [];

  const handleAddTag = (tagId: string) =>
    addAll(
      () =>
        readMonitorsWithTag(
          (page, limit) => fetchMonitors({ page, limit, tag_ids: tagId }),
          t("common.unnamed_monitor")
        ),
      t("common.add_monitors_with_tag_failed")
    );

  const handleAddGroup = (groupId: string) =>
    addAll(
      async () => {
        // The groups as they are now: one that was moved out of this group since the page read them
        // must not add its monitors
        const current = await refetchGroups({ throwOnError: true });
        return readMonitorsInGroup(
          current.data?.data ?? [],
          groupId,
          (id, page, limit) => fetchMonitors({ page, limit, group_id: id }),
          t("common.unnamed_monitor")
        );
      },
      t("monitor_groups.add_monitors_failed")
    );

  // Handle load more (scroll)
  const handleLoadMore = () => {
    if (hasNextPage && !isFetchingNextPage) {
      fetchNextPage();
    }
  };

  return (
    <div className="space-y-2">
      <SearchableMultiSelect
        options={allMonitors}
        selected={value}
        onSelect={handleSelect}
        inputValue={searchQuery}
        setInputValue={setSearchQuery}
        placeholder={t("common.select_monitors")}
        onLoadMore={handleLoadMore}
        isLoading={isLoading || isFetchingNextPage}
        nextPage={hasNextPage || false}
        hideSelected={hideSelected}
      />
      {bulk && tags.length > 0 && (
        // A pick adds the tag's monitors and leaves the field empty, ready for another tag
        <Select value="" onValueChange={handleAddTag} disabled={adding}>
          <SelectTrigger className="w-full sm:w-auto" aria-label={t("common.add_monitors_with_tag")}>
            <SelectValue placeholder={t("common.add_monitors_with_tag")} />
          </SelectTrigger>
          <SelectContent>
            {tags.map((tag) => (
              <SelectItem key={tag.id} value={tag.id!}>
                <span
                  className="inline-block h-2.5 w-2.5 rounded-full"
                  style={{ backgroundColor: tag.color }}
                  aria-hidden
                />
                {tag.name}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
      )}
      {bulk && groups.length > 0 && (
        // As the tags' field: a pick adds the monitors and leaves the field empty
        <Select value="" onValueChange={handleAddGroup} disabled={adding}>
          <SelectTrigger className="w-full sm:w-auto" aria-label={t("monitor_groups.add_monitors")}>
            <SelectValue placeholder={t("monitor_groups.add_monitors")} />
          </SelectTrigger>
          <SelectContent>
            {groupOptions(groups).map((group) => (
              <SelectItem key={group.id} value={group.id}>
                {group.label}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
      )}
    </div>
  );
};

export default SearchableMonitorSelector;
