import { useDroppable } from "@dnd-kit/core";
import type { ReactNode } from "react";
import { useLocalizedTranslation } from "@/hooks/useTranslation";
import { cn } from "@/lib/utils";
import { dropsInto, useDragState } from "./drag-state";
import type { DropTarget } from "./drop";

// Where the monitors in no group are. Dropping here takes a monitor out of its group, and puts a
// group at the end of the top level.
const UngroupedArea = ({ hasGroups, children }: { hasGroups: boolean; children: ReactNode }) => {
  const { t } = useLocalizedTranslation();
  const drag = useDragState();
  const data: DropTarget = { kind: "ungrouped" };
  const { setNodeRef } = useDroppable({ id: "ungrouped", data });
  // While a monitor of a group is dragged there is always somewhere to drop it outside the groups
  const takesOut = drag.active?.kind === "monitor" && !!drag.active.groupId;

  return (
    <div
      ref={setNodeRef}
      data-testid="ungrouped-monitors"
      className={cn("rounded-xl", hasGroups && dropsInto(drag, "") && "ring-2 ring-primary")}
    >
      {children}
      {takesOut && (
        <p className="mb-2 rounded-xl border border-dashed px-3 py-3 text-sm text-muted-foreground">
          {t("monitor_groups.drop_ungrouped")}
        </p>
      )}
    </div>
  );
};

export default UngroupedArea;
