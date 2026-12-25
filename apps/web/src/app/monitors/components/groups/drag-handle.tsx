import type { DraggableAttributes, DraggableSyntheticListeners } from "@dnd-kit/core";
import { GripVertical } from "lucide-react";
import { useLocalizedTranslation } from "@/hooks/useTranslation";

interface DragHandleProps {
  // The name of what it moves
  name: string;
  attributes: DraggableAttributes;
  listeners: DraggableSyntheticListeners;
  setActivatorNodeRef: (node: HTMLElement | null) => void;
}

const DragHandle = ({ name, attributes, listeners, setActivatorNodeRef }: DragHandleProps) => {
  const { t } = useLocalizedTranslation();
  // dnd-kit's role description is English; the button's name says what it does
  const rest: Partial<DraggableAttributes> = { ...attributes };
  delete rest["aria-roledescription"];
  return (
    <button
      type="button"
      ref={setActivatorNodeRef}
      {...rest}
      {...listeners}
      aria-label={t("monitor_groups.reorder", { name })}
      // A card opens its monitor on a click; the handle only drags
      onClick={(event) => event.stopPropagation()}
      className="flex h-8 w-6 shrink-0 cursor-grab touch-none items-center justify-center rounded-md text-muted-foreground hover:text-foreground"
    >
      <GripVertical className="h-4 w-4" aria-hidden />
    </button>
  );
};

export default DragHandle;
