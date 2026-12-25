import type { MonitorGroupModel } from "@/api/types.gen";
import { subtreeIds } from "@/app/monitors/components/groups/tree";
import { readMonitorsWithTag } from "./monitors-by-tag";
import type { Option } from "./searchable-multi-select";

// Every monitor in the group and the groups inside it. The list's group_id names direct members
// only, so each group is read, a page at a time.
export const readMonitorsInGroup = async (
  groups: MonitorGroupModel[],
  groupId: string,
  fetchPage: (groupId: string, page: number, limit: number) => Promise<{ id?: string; name?: string }[]>,
  unnamed: string
): Promise<Option[]> => {
  const monitors: Option[] = [];
  for (const id of subtreeIds(groups, groupId)) {
    monitors.push(...(await readMonitorsWithTag((page, limit) => fetchPage(id, page, limit), unnamed)));
  }
  return monitors;
};
