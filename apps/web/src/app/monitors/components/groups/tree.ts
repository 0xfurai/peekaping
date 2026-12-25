import type { MonitorGroupModel } from "@/api/types.gen";

// The monitor groups as a tree. The API lists every group of the workspace in one flat list, in
// their order; these keep that order among the groups of one parent.

export interface GroupNode {
  group: MonitorGroupModel;
  children: GroupNode[];
}

export const buildGroupTree = (groups: MonitorGroupModel[]): GroupNode[] => {
  const nodes = new Map(groups.map((group) => [group.id, { group, children: [] as GroupNode[] }]));
  const top: GroupNode[] = [];
  for (const node of nodes.values()) {
    const parent = nodes.get(node.group.parent_id);
    (parent ? parent.children : top).push(node);
  }
  return top;
};

// The group and every group inside it, each group before what is inside it
export const subtreeIds = (groups: MonitorGroupModel[], id: string): Set<string> => {
  const ids = new Set([id]);
  // A Set grows while it is walked, so this reaches the groups at any depth
  for (const parent of ids) {
    for (const group of groups) if (group.parent_id === parent) ids.add(group.id);
  }
  return ids;
};

export interface GroupOption {
  id: string;
  // The names from the top down, such as "Europe / Berlin"
  label: string;
}

// Every group for a select, each before the groups inside it
export const groupOptions = (groups: MonitorGroupModel[]): GroupOption[] => {
  const walk = (nodes: GroupNode[], path: string): GroupOption[] =>
    nodes.flatMap(({ group, children }) => {
      const label = path + group.name;
      return [{ id: group.id, label }, ...walk(children, `${label} / `)];
    });
  return walk(buildGroupTree(groups), "");
};
