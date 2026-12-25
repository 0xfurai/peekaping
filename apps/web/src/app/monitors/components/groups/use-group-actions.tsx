import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useRef, useState } from "react";
import {
  deleteMonitorGroupsByIdMutation,
  patchMonitorGroupsByIdMutation,
  postMonitorGroupsByIdPauseMutation,
  postMonitorGroupsByIdResumeMutation,
  postMonitorGroupsMutation,
} from "@/api/@tanstack/react-query.gen";
import type { MonitorGroupModel } from "@/api/types.gen";
import { useLocalizedTranslation } from "@/hooks/useTranslation";
import { showLimitReached } from "@/lib/limit-errors";
import { commonMutationErrorHandler } from "@/lib/utils";
import GroupConfirmDialog from "./group-confirm-dialog";
import type { GroupActions } from "./group-menu";
import GroupNameDialog from "./group-name-dialog";
import { refreshAfterGroupChange } from "./refresh";

// The dialog that is open: a new group (inside a parent, or at the top), or one asked of a group
type Asking =
  | { kind: "create"; parent?: MonitorGroupModel }
  | { kind: "rename" | "pause" | "delete"; group: MonitorGroupModel };

// Creating, renaming, moving, pausing, resuming and deleting groups, with the dialogs that ask first.
// onCreatedInside opens the group a new one was put in.
export const useGroupActions = (onCreatedInside: (parentId: string) => void) => {
  const { t } = useLocalizedTranslation();
  const queryClient = useQueryClient();
  const [asking, setAsking] = useState<Asking | null>(null);
  const close = () => setAsking(null);
  const newGroupButton = useRef<HTMLButtonElement>(null);
  // The group last deleted, whose menu button had the focus and goes with it
  const deletedId = useRef<string>(undefined);

  const done = {
    // The dialog that asked. By the time the answer comes, it can be closed and another one open.
    onMutate: () => ({ asked: asking }),
    onSuccess: (_data: unknown, _variables: unknown, { asked }: { asked: Asking | null }) =>
      setAsking((open) => (open === asked ? null : open)),
    onError: commonMutationErrorHandler(t("monitor_groups.save_failed")),
    onSettled: () => refreshAfterGroupChange(queryClient),
  };
  const create = useMutation({ ...postMonitorGroupsMutation(), ...done });
  const update = useMutation({ ...patchMonitorGroupsByIdMutation(), ...done });
  const pause = useMutation({ ...postMonitorGroupsByIdPauseMutation(), ...done });
  // Resuming can pass the workspace's limit of active monitors, and then nothing is resumed
  const resume = useMutation({
    ...postMonitorGroupsByIdResumeMutation(),
    ...done,
    onError: showLimitReached(t, done.onError),
  });
  const remove = useMutation({
    ...deleteMonitorGroupsByIdMutation(),
    ...done,
    onSuccess: (data, variables, context) => {
      deletedId.current = variables.path.id;
      done.onSuccess(data, variables, context);
    },
  });

  const actions: GroupActions = {
    rename: (group) => setAsking({ kind: "rename", group }),
    createInside: (parent) => setAsking({ kind: "create", parent }),
    move: (group, parentId) => update.mutate({ path: { id: group.id }, body: { parent_id: parentId } }),
    pause: (group) => setAsking({ kind: "pause", group }),
    resume: (group) => resume.mutate({ path: { id: group.id } }),
    remove: (group) => setAsking({ kind: "delete", group }),
  };

  const createTopLevel = () => setAsking({ kind: "create" });

  const dialogs = (
    <>
      {asking?.kind === "create" && (
        <GroupNameDialog
          title={t(asking.parent ? "monitor_groups.new_group_inside" : "monitor_groups.new_group")}
          description={asking.parent?.name}
          submitLabel={t("common.create")}
          pending={create.isPending}
          onClose={close}
          onSubmit={(name) => {
            const parentId = asking.parent?.id;
            create.mutate(
              { body: { name, parent_id: parentId ?? "" } },
              { onSuccess: () => parentId && onCreatedInside(parentId) }
            );
          }}
        />
      )}
      {asking?.kind === "rename" && (
        <GroupNameDialog
          title={t("monitor_groups.rename")}
          initialName={asking.group.name}
          submitLabel={t("common.save")}
          pending={update.isPending}
          onClose={close}
          onSubmit={(name) => update.mutate({ path: { id: asking.group.id }, body: { name } })}
        />
      )}
      {asking?.kind === "pause" && (
        <GroupConfirmDialog
          title={t("monitor_groups.pause_title", { name: asking.group.name })}
          description={t("monitor_groups.pause_description")}
          confirmLabel={t("monitor_groups.pause_all")}
          pending={pause.isPending}
          onClose={close}
          onConfirm={() => pause.mutate({ path: { id: asking.group.id } })}
        />
      )}
      {asking?.kind === "delete" && (
        <GroupConfirmDialog
          title={t("monitor_groups.delete_title", { name: asking.group.name })}
          description={t("monitor_groups.delete_description")}
          confirmLabel={t("common.delete")}
          destructive
          pending={remove.isPending}
          onClose={close}
          onConfirm={() => remove.mutate({ path: { id: asking.group.id } })}
          focusAfter={() => (deletedId.current === asking.group.id ? newGroupButton.current : null)}
        />
      )}
    </>
  );

  return { actions, createTopLevel, newGroupButton, dialogs };
};
