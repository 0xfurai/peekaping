import { useDraggable, useDroppable } from "@dnd-kit/core";
import { X } from "lucide-react";
import DragHandle from "@/app/monitors/components/groups/drag-handle";
import DropLine from "@/app/monitors/components/groups/drop-line";
import type { Option } from "@/components/searchable-multi-select";
import { useLocalizedTranslation } from "@/hooks/useTranslation";
import { cn } from "@/lib/utils";
import { useDropState } from "./drop-state";
import type { DraggedMonitor, NamedDropPlace } from "./page-monitors-drag-and-drop";

const PageMonitorRow = ({ monitor, onRemove }: { monitor: Option; onRemove: () => void }) => {
  const { t } = useLocalizedTranslation();
  const id = `row:${monitor.value}`;
  const data: DraggedMonitor & NamedDropPlace = { kind: "row", id: monitor.value, name: monitor.label };
  const drag = useDraggable({ id, data });
  const { setNodeRef: setDropRef } = useDroppable({ id, data });
  const drop = useDropState();
  const side = drop?.place.kind === "row" && drop.place.id === monitor.value ? drop.side : undefined;

  return (
    <li
      ref={(node) => {
        drag.setNodeRef(node);
        setDropRef(node);
      }}
      className={cn(
        "relative flex min-h-10 items-center gap-2 rounded-md border bg-card px-1 text-sm",
        drag.isDragging && "opacity-40"
      )}
      data-testid="page-monitor"
    >
      <DropLine side={side} />
      <DragHandle
        name={monitor.label}
        attributes={drag.attributes}
        listeners={drag.listeners}
        setActivatorNodeRef={drag.setActivatorNodeRef}
      />
      <span className="min-w-0 flex-1 truncate" data-testid="page-monitor-name">{monitor.label}</span>
      <button
        type="button"
        onClick={onRemove}
        aria-label={t("status_pages.sections.remove_monitor", { name: monitor.label })}
        className="flex h-8 w-8 shrink-0 items-center justify-center rounded-md text-muted-foreground hover:text-foreground"
      >
        <X className="h-4 w-4" aria-hidden />
      </button>
    </li>
  );
};

// The place after a list's last monitor. An empty list shows it as a box that says so.
const ListEnd = ({ containerKey, name, emptyText }: { containerKey: string; name: string; emptyText?: string }) => {
  const data: NamedDropPlace = { kind: "end", key: containerKey, name };
  const { setNodeRef } = useDroppable({ id: `end:${containerKey}`, data });
  const drop = useDropState();
  const side = drop?.place.kind === "end" && drop.place.key === containerKey ? drop.side : undefined;

  return (
    <div
      ref={setNodeRef}
      className={cn(
        "relative",
        emptyText ? "rounded-md border border-dashed p-3 text-center text-sm text-muted-foreground" : "h-3"
      )}
      data-testid="page-monitors-end"
    >
      <DropLine side={side} />
      {emptyText}
    </div>
  );
};

// One list of the page's monitors, in order: those of a section, or those in none
const PageMonitorList = ({
  containerKey,
  name,
  monitors,
  emptyText,
  onRemove,
}: {
  containerKey: string;
  // The section's name, for the announcements of a drag
  name: string;
  monitors: Option[];
  emptyText: string;
  onRemove: (monitorId: string) => void;
}) => (
  <div>
    {monitors.length > 0 && (
      <ul className="space-y-1">
        {monitors.map((monitor) => (
          <PageMonitorRow key={monitor.value} monitor={monitor} onRemove={() => onRemove(monitor.value)} />
        ))}
      </ul>
    )}
    <ListEnd containerKey={containerKey} name={name} emptyText={monitors.length === 0 ? emptyText : undefined} />
  </div>
);

export default PageMonitorList;
