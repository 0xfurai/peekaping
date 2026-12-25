import { cn } from "@/lib/utils";

// The dot that stands for a status, in the colour of the text class it is given. Always beside the
// status in words, so it is hidden from screen readers.
export const StatusDot = ({ className, large = false }: { className?: string; large?: boolean }) => (
  <span
    aria-hidden
    className={cn(
      "flex shrink-0 items-center justify-center rounded-full bg-current/20",
      large ? "size-10" : "size-4",
      className
    )}
  >
    <span className={cn("rounded-full bg-current", large ? "size-3" : "size-2")} />
  </span>
);
