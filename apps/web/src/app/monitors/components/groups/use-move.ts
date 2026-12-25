import { useMutation, useQueryClient, type InfiniteData } from "@tanstack/react-query";
import { postMonitorGroupsByIdMove, postMonitorsByIdMove, type MonitorMonitorResponseDto } from "@/api";
import { getMonitorGroupsQueryKey, getMonitorsInfiniteQueryKey } from "@/api/@tanstack/react-query.gen";
import type { UtilsApiResponseArrayMonitorGroupModel, UtilsApiResponseArrayMonitorMonitorResponseDto } from "@/api/types.gen";
import { useLocalizedTranslation } from "@/hooks/useTranslation";
import { commonMutationErrorHandler } from "@/lib/utils";
import type { Move } from "./drop";
import { moveGroup, moveMonitorInList } from "./move-cache";
import { NO_GROUP } from "./queries";
import { refreshAfterGroupChange } from "./refresh";

type MonitorPages = InfiniteData<UtilsApiResponseArrayMonitorMonitorResponseDto>;

interface Moving {
  move: Move;
  // The dragged monitor, when it is one
  monitor?: MonitorMonitorResponseDto;
}

// Saves a move, showing it at once. A refused one puts the list back and says so.
export const useMove = () => {
  const { t } = useLocalizedTranslation();
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: async ({ move }: Moving) => {
      const path = { id: move.id };
      const neighbour = { before_id: move.beforeId, after_id: move.afterId };
      if (move.kind === "monitor") {
        await postMonitorsByIdMove({ path, body: { group_id: move.groupId, ...neighbour }, throwOnError: true });
      } else {
        await postMonitorGroupsByIdMove({ path, body: { parent_id: move.parentId, ...neighbour }, throwOnError: true });
      }
    },
    onMutate: async ({ move, monitor }: Moving) => {
      const lists = { queryKey: getMonitorsInfiniteQueryKey() };
      const groups = { queryKey: getMonitorGroupsQueryKey() };
      // So that an answer already on its way doesn't undo what is shown
      await Promise.all([queryClient.cancelQueries(lists), queryClient.cancelQueries(groups)]);
      const before = [...queryClient.getQueriesData(lists), ...queryClient.getQueriesData(groups)];

      if (move.kind === "group") {
        queryClient.setQueryData<UtilsApiResponseArrayMonitorGroupModel>(
          getMonitorGroupsQueryKey(),
          (old) => old && { ...old, data: moveGroup(old.data ?? [], move) }
        );
      } else if (monitor) {
        for (const [key, data] of queryClient.getQueriesData<MonitorPages>(lists)) {
          const groupId = (key[0] as { query?: { group_id?: string } }).query?.group_id;
          // Only the lists of one group, or of the ungrouped, are reordered; a filtered list isn't
          if (!data || !groupId) continue;
          queryClient.setQueryData(
            key,
            moveMonitorInList(data, groupId === NO_GROUP ? "" : groupId, monitor, move)
          );
        }
      }
      return { before };
    },
    onError: (error, _moving, context) => {
      for (const [key, data] of context?.before ?? []) queryClient.setQueryData(key, data);
      commonMutationErrorHandler(t("monitor_groups.move_failed"))(error);
    },
    onSettled: () => refreshAfterGroupChange(queryClient),
  });
};
