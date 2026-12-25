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
        "mb-2 rounded-xl border border-dashed border-transparent px-3 py-3 text-sm text-muted-foreground",
        editing && "border-border"
      )}
    >
      {t("monitor_groups.empty")}
    </p>
  );
};

// The groups of one parent, or of the top level
export const GroupSections = ({ nodes }: { nodes: GroupNode[] }) => (
  <SortableContext items={nodes.map((node) => `group:${node.group.id}`)}>
    {nodes.map((node) => (
      <GroupSection key={node.group.id} node={node} />
    ))}
  </SortableContext>
);

// A group: its header, and while open the groups inside it and then its own monitors. A closed
// group loads no monitors.
const GroupSection = ({ node }: { node: GroupNode }) => {
  const { group, children } = node;
  const { collapsed, toggle } = useGroupList();
  const drag = useDragState();
  const bodyId = useId();
  const open = !collapsed.has(group.id);

  return (
    <section data-testid="monitor-group" aria-label={group.name} className="relative flow-root">
      <DropLine side={dropSide(drag, "group", group.id)} />
      <GroupHeader group={group} open={open} bodyId={bodyId} onToggle={() => toggle(group.id)} />

      {open && (
        <div id={bodyId} className="ml-2 border-l pl-2 sm:ml-4 sm:pl-3">
          <GroupSections nodes={children} />
          <GroupMonitors groupId={group.id} empty={children.length === 0 && <EmptyGroup groupId={group.id} />} />
        </div>
      )}
    </section>
  );
};
