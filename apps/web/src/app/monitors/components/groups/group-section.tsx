import { useDroppable } from "@dnd-kit/core";
import { SortableContext } from "@dnd-kit/sortable";
import { useId } from "react";
import { useLocalizedTranslation } from "@/hooks/useTranslation";
import { cn } from "@/lib/utils";
import { dropSide, useDragState } from "./drag-state";
import type { DropTarget } from "./drop";
import DropLine from "./drop-line";
import GroupHeader from "./group-header";
import { useGroupList } from "./group-list-context";
import GroupMonitors from "./group-monitors";
import type { GroupNode } from "./tree";

const EmptyGroup = ({ groupId }: { groupId: string }) => {
  const { t } = useLocalizedTranslation();
  const { editing } = useGroupList();
  const data: DropTarget = { kind: "into", id: groupId };
  const { setNodeRef } = useDroppable({ id: `empty:${groupId}`, data });
  return (
    <p
      ref={setNodeRef}
      className={cn(
        "border-t px-4 py-3 text-sm text-muted-foreground",
        editing && "border-dashed"
      )}
    >
      {t("monitor_groups.empty")}
    </p>
  );
};

// The groups of one parent, or of the top level
export const GroupSections = ({ nodes, nested = false }: { nodes: GroupNode[]; nested?: boolean }) => (
  <SortableContext items={nodes.map((node) => `group:${node.group.id}`)}>
    {nodes.map((node) => (
      <GroupSection key={node.group.id} node={node} nested={nested} />
    ))}
  </SortableContext>
);

// A group is a panel, and one inside it a part of that panel: its header, and while open the groups
// inside it and then its own monitors. A closed group loads no monitors.
const GroupSection = ({ node, nested }: { node: GroupNode; nested: boolean }) => {
  const { group, children } = node;
  const { collapsed, toggle } = useGroupList();
  const drag = useDragState();
  const bodyId = useId();
  const open = !collapsed.has(group.id);

  return (
    <section data-testid="monitor-group" aria-label={group.name} className={cn("relative", nested ? "border-t pl-4 sm:pl-6" : "mb-5 rounded-2xl border bg-card shadow-panel")}>
      <DropLine side={dropSide(drag, "group", group.id)} />
      <GroupHeader group={group} open={open} bodyId={bodyId} onToggle={() => toggle(group.id)} />

      {open && (
        <div id={bodyId}>
          <GroupSections nodes={children} nested />
          <GroupMonitors groupId={group.id} empty={children.length === 0 && <EmptyGroup groupId={group.id} />} />
        </div>
      )}
    </section>
  );
};
