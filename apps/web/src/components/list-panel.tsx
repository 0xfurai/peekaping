import type { ReactNode } from "react";
import { Search, type LucideIcon } from "lucide-react";
import { Input } from "@/components/ui/input";
import { Skeleton } from "@/components/ui/skeleton";
import { cn } from "@/lib/utils";

// The panel a list is on. Its rows are separated by a rule, not each on a card of its own.
export const ListPanel = ({ className, children }: { className?: string; children: ReactNode }) => (
  <div className={cn("divide-y overflow-hidden rounded-2xl border bg-card shadow-panel", className)}>{children}</div>
);

// The panel while its rows load
export const ListSkeleton = ({ rows, className }: { rows: number; className?: string }) => (
  <ListPanel className={className}>
    {Array.from({ length: rows }, (_, i) => (
      <div key={i} className="flex h-[68px] items-center gap-4 px-5">
        <Skeleton className="size-9 rounded-xl" />
        <div className="space-y-2">
          <Skeleton className="h-3.5 w-40" />
          <Skeleton className="h-3 w-24" />
        </div>
      </div>
    ))}
  </ListPanel>
);

// One thing in a list: an icon for its kind, its name, a quiet line about it, and its buttons
export const ListRow = ({
  icon: Icon,
  title,
  badges,
  meta,
  actions,
  dimmed = false,
  onClick,
}: {
  icon: LucideIcon;
  title: ReactNode;
  badges?: ReactNode;
  meta?: ReactNode;
  actions?: ReactNode;
  dimmed?: boolean;
  onClick: () => void;
}) => (
  <div
    data-testid="list-row"
    className="flex cursor-pointer items-center gap-4 px-5 py-3.5 transition-colors hover:bg-accent/50"
    onClick={onClick}
  >
    <span
      aria-hidden
      className={cn(
        "flex size-9 shrink-0 items-center justify-center rounded-xl border bg-secondary/60 text-muted-foreground",
        dimmed && "opacity-50"
      )}
    >
      <Icon className="size-4" />
    </span>
    <div className={cn("min-w-0 flex-1", dimmed && "opacity-60")}>
      <div className="flex flex-wrap items-center gap-x-2.5 gap-y-1">
        <h3 className="min-w-0 font-medium">
          {/* The row's click, for the keyboard: it has no handler of its own */}
          <button type="button" className="block max-w-full cursor-pointer truncate rounded-sm text-left">
            {title}
          </button>
        </h3>
        {badges}
      </div>
      {meta && <div className="mt-0.5 text-sm text-muted-foreground">{meta}</div>}
    </div>
    {actions && <div className="flex shrink-0 items-center gap-1 text-muted-foreground">{actions}</div>}
  </div>
);

// The line above a list: its search, and whatever else narrows it
export const ListToolbar = ({
  id,
  label,
  placeholder,
  value,
  onChange,
  children,
}: {
  id: string;
  label: string;
  placeholder: string;
  value: string;
  onChange: (value: string) => void;
  children?: ReactNode;
}) => (
  <div className="mb-5 flex flex-wrap items-center gap-2">
    <SearchInput id={id} label={label} placeholder={placeholder} value={value} onChange={onChange} />
    {children}
  </div>
);

export const SearchInput = ({
  id,
  label,
  placeholder,
  value,
  onChange,
}: {
  id: string;
  label: string;
  placeholder: string;
  value: string;
  onChange: (value: string) => void;
}) => (
  <div className="relative w-full sm:w-auto sm:min-w-52 sm:flex-1">
    <Search
      className="pointer-events-none absolute top-1/2 left-3 size-4 -translate-y-1/2 text-muted-foreground"
      aria-hidden
    />
    <Input
      id={id}
      aria-label={label}
      placeholder={placeholder}
      value={value}
      onChange={(event) => onChange(event.target.value)}
      className="pl-9"
    />
  </div>
);
