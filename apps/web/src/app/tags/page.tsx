import { useInfiniteQuery, useQueryClient } from "@tanstack/react-query";
import {
  getTagsInfiniteOptions,
  deleteTagsByIdMutation,
} from "@/api/@tanstack/react-query.gen";
import Layout from "@/layout";
import { type TagModel } from "@/api";
import { useState, useCallback, useEffect } from "react";
import { useDebounce } from "@/hooks/useDebounce";
import { useSearchParams } from "@/hooks/useSearchParams";
import { useIntersectionObserver } from "@/hooks/useIntersectionObserver";
import { useDelayedLoading } from "@/hooks/useDelayedLoading";
import { ListPanel, ListRow, ListSkeleton, ListToolbar } from "@/components/list-panel";
import EmptyList from "@/components/empty-list";
import { useLocalizedTranslation } from "@/hooks/useTranslation";
import { Button } from "@/components/ui/button";
import { Tag as TagIcon, Trash2 } from "lucide-react";
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from "@/components/ui/alert-dialog";
import { toast } from "sonner";
import { useMutation } from "@tanstack/react-query";
import {
  commonMutationErrorHandler,
  invalidateByPartialQueryKey,
} from "@/lib/utils";
import { useNavigate } from "react-router-dom";
import { useWorkspacePath } from "@/hooks/useWorkspacePath";

const TagsPage = () => {
  const queryClient = useQueryClient();
  const navigate = useNavigate();
  const workspacePath = useWorkspacePath();
  const { t } = useLocalizedTranslation();
  const { getParam, updateSearchParams, clearAllParams, hasParams } =
    useSearchParams();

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

  // Dialog states
  const [deleteDialogOpen, setDeleteDialogOpen] = useState(false);
  const [selectedTag, setSelectedTag] = useState<TagModel | null>(null);

  const { data, isLoading, fetchNextPage, hasNextPage, isFetchingNextPage } =
    useInfiniteQuery({
      ...getTagsInfiniteOptions({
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

  const tags =(data?.pages.flatMap((page) => page.data || []) ||
    []) as TagModel[];

  // Delete mutation
  const deleteMutation = useMutation({
    ...deleteTagsByIdMutation({ path: { id: selectedTag?.id || "" } }),
    onSuccess: () => {
      toast.success(t("messages.tag_delete_success"));
      setDeleteDialogOpen(false);
      setSelectedTag(null);
      invalidateByPartialQueryKey(queryClient, { _id: "getTags" });
    },
    onError: commonMutationErrorHandler(t("messages.tag_delete_error")),
  });

  // Infinite scroll logic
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

  const handleEdit = (tag: TagModel) => {
    navigate(workspacePath(`/tags/${tag.id}/edit`));
  };

  const handleDelete = (tag: TagModel) => {
    setSelectedTag(tag);
    setDeleteDialogOpen(true);
  };

  const handleCreate = () => {
    navigate(workspacePath("/tags/new"));
  };

  return (
    <Layout pageName={t("navigation.tags")} onCreate={handleCreate}>
      <div>
        <ListToolbar
          id="search-tags"
          label={t("common.search")}
          placeholder={t("tags.search_placeholder")}
          value={search}
          onChange={setSearch}
        >
          {hasParams() && (
            <Button variant="ghost" onClick={clearAllFilters}>
              {t("common.clear_all_filters")}
            </Button>
          )}
        </ListToolbar>

        {/* Tags list */}
        {tags.length === 0 && shouldShowSkeleton && (
          <ListSkeleton rows={6} />
        )}

        {/* No tags state */}
        {tags.length === 0 && !isLoading && (
          <EmptyList
            title={t("tags.empty_state.title")}
            text={t("tags.empty_state.description")}
            actionText={t("tags.empty_state.action")}
            onClick={handleCreate}
          />
        )}

        {tags.length > 0 && (
          <ListPanel>
            {tags.map((tag) => (
              <ListRow
                key={tag.id}
                icon={TagIcon}
                title={
                  <span className="flex items-center gap-2">
                    <span
                      className="size-2.5 shrink-0 rounded-full"
                      style={{ backgroundColor: tag.color }}
                      aria-hidden
                    />
                    {tag.name}
                  </span>
                }
                meta={
                  <span className="flex flex-wrap gap-x-3">
                    {tag.description && <span className="min-w-0 break-words">{tag.description}</span>}
                    <span>
                      {t("common.created")}: {new Date(tag.created_at!).toLocaleDateString()}
                    </span>
                  </span>
                }
                onClick={() => handleEdit(tag)}
                actions={
                  <Button
                    variant="ghost"
                    size="icon"
                    className="hover:text-destructive"
                    aria-label={`${t("common.delete")} ${tag.name}`}
                    onClick={(event) => {
                      event.stopPropagation();
                      handleDelete(tag);
                    }}
                  >
                    <Trash2 />
                  </Button>
                }
              />
            ))}
          </ListPanel>
        )}

        {/* Sentinel for infinite scroll */}
        <div ref={sentinelRef} style={{ height: 1 }} />
        {isFetchingNextPage && (
          <ListSkeleton rows={3} />
        )}

        {/* Delete Confirmation Dialog */}
        <AlertDialog open={deleteDialogOpen} onOpenChange={setDeleteDialogOpen}>
          <AlertDialogContent>
            <AlertDialogHeader>
              <AlertDialogTitle>{t("common.confirm_delete_title_short")}</AlertDialogTitle>
              <AlertDialogDescription>
                {t("tags.confirm_delete_description", { name: selectedTag?.name })}
              </AlertDialogDescription>
            </AlertDialogHeader>
            <AlertDialogFooter>
              <AlertDialogCancel>{t("common.cancel")}</AlertDialogCancel>
              <AlertDialogAction
                onClick={() =>
                  deleteMutation.mutate({ path: { id: selectedTag?.id || "" } })
                }
                className="bg-destructive text-white hover:bg-destructive/90"
                disabled={deleteMutation.isPending}
              >
                {t("common.delete")}
              </AlertDialogAction>
            </AlertDialogFooter>
          </AlertDialogContent>
        </AlertDialog>
      </div>
    </Layout>
  );
};

export default TagsPage;
