import type { MonitorGroupModel } from "@/api/types.gen";
import { groupOptions, subtreeIds } from "./tree";

// What can be done to a group. The menu lists these; use-group-actions does them.
export interface GroupActions {
  rename: (group: MonitorGroupModel) => void;
  createInside: (group: MonitorGroupModel) => void;
  // parentId "" is the top level
  move: (group: MonitorGroupModel, parentId: string) => void;
  pause: (group: MonitorGroupModel) => void;
  resume: (group: MonitorGroupModel) => void;
  remove: (group: MonitorGroupModel) => void;
}

export interface GroupMenuItem {
  key: string;
  label: string;
  hint?: string;
  disabled?: boolean;
  destructive?: boolean;
  onSelect?: () => void;
  // A submenu
  children?: GroupMenuItem[];
}

type Translate = (key: string) => string;

// Where the group can go: the top level or another group, but not itself or one inside it. Where it
// is now is listed and off.
const moveTargets = (
  t: Translate,
  group: MonitorGroupModel,
  groups: MonitorGroupModel[],
  actions: GroupActions
): GroupMenuItem[] => {
  const inside = subtreeIds(groups, group.id);
  return [{ id: "", label: t("monitor_groups.top_level") }, ...groupOptions(groups)]
    .filter(({ id }) => !inside.has(id))
    .map(({ id, label }) => ({
      key: id || "top",
      label,
      disabled: id === group.parent_id,
      onSelect: () => actions.move(group, id),
    }));
};

export const groupMenuItems = (
  t: Translate,
  group: MonitorGroupModel,
  groups: MonitorGroupModel[],
  actions: GroupActions
): GroupMenuItem[] => [
  { key: "rename", label: t("monitor_groups.rename"), onSelect: () => actions.rename(group) },
  { key: "new_inside", label: t("monitor_groups.new_group_inside"), onSelect: () => actions.createInside(group) },
  { key: "move", label: t("monitor_groups.move_to"), children: moveTargets(t, group, groups, actions) },
  {
    key: "pause",
    label: t("monitor_groups.pause_all"),
    disabled: group.monitor_count === 0,
    onSelect: () => actions.pause(group),
  },
  {
    key: "resume",
    label: t("monitor_groups.resume_all"),
    hint: t("monitor_groups.resume_all_hint"),
    disabled: group.monitor_count === 0,
    onSelect: () => actions.resume(group),
  },
  { key: "delete", label: t("common.delete"), destructive: true, onSelect: () => actions.remove(group) },
];
