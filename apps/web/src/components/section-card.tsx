import type { ComponentProps, ReactNode } from "react";
import { cn } from "@/lib/utils";
import { CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";

// A Card for a page made of several, such as a form or the settings: where there is room its header
// stands beside its content, and only the content is on a panel. It takes what a Card does, with a
// CardHeader and a CardContent directly inside it.
export const SectionCard = ({ className, danger = false, ...props }: ComponentProps<"div"> & { danger?: boolean }) => (
  <div className="@container scroll-mt-6">
    <div
      data-slot="card"
      className={cn(
        "grid grid-cols-[minmax(0,1fr)] items-start gap-x-10 gap-y-4 @3xl:grid-cols-[minmax(0,17rem)_minmax(0,1fr)]",
        "*:data-[slot=card-header]:px-0 @3xl:*:data-[slot=card-header]:pt-5",
        "*:data-[slot=card-content]:rounded-2xl *:data-[slot=card-content]:border *:data-[slot=card-content]:bg-card *:data-[slot=card-content]:p-5 *:data-[slot=card-content]:shadow-panel @3xl:*:data-[slot=card-content]:p-6",
        danger && "*:data-[slot=card-content]:border-destructive/40",
        className
      )}
      {...props}
    />
  </div>
);

// One section of a form: a title and what it is about, beside its fields
export const FormSection = ({
  title,
  description,
  children,
}: {
  title: ReactNode;
  description?: ReactNode;
  children: ReactNode;
}) => (
  <SectionCard>
    <CardHeader>
      <CardTitle className="leading-snug">
        <h2>{title}</h2>
      </CardTitle>
      {description && <CardDescription>{description}</CardDescription>}
    </CardHeader>
    <CardContent className="space-y-5">{children}</CardContent>
  </SectionCard>
);

// The row that ends a form of sections, with its buttons under the panels
export const FormActions = ({ children }: { children: ReactNode }) => (
  <div className="@container">
    <div className="flex flex-wrap gap-2 @3xl:pl-[calc(17rem+2.5rem)]">{children}</div>
  </div>
);
