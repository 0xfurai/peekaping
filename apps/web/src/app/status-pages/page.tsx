import { useInfiniteQuery } from "@tanstack/react-query";
import { getStatusPagesInfiniteOptions } from "@/api/@tanstack/react-query.gen";
import Layout from "@/layout";
import { useNavigate } from "react-router-dom";
import type { StatusPageModel } from "@/api";
import { useState, useCallback, useEffect } from "react";
import { useDebounce } from "@/hooks/useDebounce";
import { useSearchParams } from "@/hooks/useSearchParams";
import StatusPageCard from "./components/status-page-card";
import { useIntersectionObserver } from "@/hooks/useIntersectionObserver";
import { useDelayedLoading } from "@/hooks/useDelayedLoading";
import { ListPanel, ListSkeleton, ListToolbar } from "@/components/list-panel";
import EmptyList from "@/components/empty-list";
import { Button } from "@/components/ui/button";
import { useLocalizedTranslation } from "@/hooks/useTranslation";
import { useWorkspacePath } from "@/hooks/useWorkspacePath";

const StatusPagesPage = () => {
  const navigate = useNavigate();
  const workspacePath = useWorkspacePath();
  const { getParam, updateSearchParams, clearAllParams, hasParams } =
    useSearchParams();
  const { t } = useLocalizedTranslation();

  // Initialize search from URL params
  const [search, setSearch] = useState(getParam("q") || "");
  const debouncedSearch = useDebounce(search, 400);

  // Update URL when debounced search changes
  useEffect(() => {
    updateSearchParams({ q: debouncedSearch });
  }, [debouncedSearch, updateSearchParams]);

  const clearAllFilters = () => {
    setSearch("");
    clearAllParams();
  };

  const { data, isLoading, fetchNextPage, hasNextPage, isFetchingNextPage } =
    useInfiniteQuery({
      ...getStatusPagesInfiniteOptions({
        query: {
          limit: 20,
          q: debouncedSearch || undefined,
        },
      }),
      getNextPageParam: (lastPage, pages) => {
        const lastLength = lastPage.data?.length || 0;
        if (lastLength < 20) return undefined;
        return pages.length;
      },
      initialPageParam: 0,
      enabled: true,
    });

  const shouldShowSkeleton = useDelayedLoading(isLoading, 200);

  const statusPages =(data?.pages.flatMap((page) => page.data || []) ||
    []) as StatusPageModel[];

  const handleObserver = useCallback(
    (entries: IntersectionObserverEntry[]) => {
      const [entry] = entries;
      if (entry.isIntersecting && hasNextPage && !isFetchingNextPage) {
        fetchNextPage();
      }
    },
    [fetchNextPage, hasNextPage, isFetchingNextPage]
  );

  const { ref: sentinelRef } =
    useIntersectionObserver<HTMLDivElement>(handleObserver);

  return (
    <Layout
      pageName={t("status_pages.page_name")}
      onCreate={() => {
        navigate(workspacePath("/status-pages/new"));
      }}
    >
      <div>
        <ListToolbar
          id="search-status-pages"
          label={t("status_pages.search_label")}
          placeholder={t("status_pages.search_placeholder")}
          value={search}
          onChange={setSearch}
        >
          {hasParams() && (
            <Button variant="ghost" onClick={clearAllFilters}>
              {t("common.clear_all_filters")}
            </Button>
          )}
        </ListToolbar>

        {statusPages.length === 0 && shouldShowSkeleton && (
          <ListSkeleton rows={7} />
        )}

        {/* Status pages list */}
        {statusPages.length > 0 && (
          <ListPanel>
            {statusPages.map((statusPage) => (
              <StatusPageCard
                key={statusPage.id}
                statusPage={statusPage}
                onClick={() => navigate(workspacePath(`/status-pages/${statusPage.id}/edit`))}
              />
            ))}
          </ListPanel>
        )}

        {/* Sentinel for infinite scroll */}
        <div ref={sentinelRef} style={{ height: 1 }} />
        {isFetchingNextPage && (
          <ListSkeleton rows={3} />
        )}

        {/* Empty state */}
        {statusPages.length === 0 && !isLoading && (
          <EmptyList
            title={t("status_pages.messages.no_status_pages_found")}
            text={t("status_pages.messages.get_started_by_creating_your_first_status_page")}
            actionText={t("status_pages.messages.create_your_first_status_page")}
            onClick={() => navigate(workspacePath("/status-pages/new"))}
          />
        )}
      </div>
    </Layout>
  );
};

export default StatusPagesPage;
