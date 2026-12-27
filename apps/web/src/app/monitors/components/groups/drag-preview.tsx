import { GripVertical } from "lucide-react";

// What follows the pointer during a drag, set off it, so that what it is over stays in sight
const DragPreview = ({ name }: { name: string }) => (
  <div data-testid="drag-preview" className="flex h-12 w-fit max-w-full translate-x-4 translate-y-4 cursor-grabbing items-center gap-2 rounded-xl border bg-card px-3 font-bold shadow-lg">
    <GripVertical className="h-4 w-4 shrink-0" aria-hidden />
    <span className="truncate">{name}</span>
  </div>
);

export default DragPreview;
