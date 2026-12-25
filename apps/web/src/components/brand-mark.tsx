import { ArrowUp } from "lucide-react";

// The app's mark: the arrow of its icon on a lit tile
export const BrandMark = () => (
  <span
    aria-hidden
    className="flex size-6 shrink-0 items-center justify-center rounded-lg bg-primary bg-linear-to-br from-white/25 to-transparent text-primary-foreground shadow-control"
  >
    <ArrowUp className="size-3.5" strokeWidth={3} />
  </span>
);
