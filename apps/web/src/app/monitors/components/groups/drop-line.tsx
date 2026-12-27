import { cn } from "@/lib/utils";

// The line that shows where the dragged one would land, above or below the element it is in
const DropLine = ({ side }: { side?: "before" | "after" }) =>
  side ? (
    <span
      aria-hidden
      data-testid="drop-line"
      className={cn(
        "pointer-events-none absolute inset-x-0 z-10 h-0.5 rounded bg-primary",
        side === "before" ? "-top-px" : "-bottom-px"
      )}
    />
  ) : null;

export default DropLine;
