import { SidebarTrigger } from "@/components/ui/sidebar";
import { Button } from "./ui/button";
import { ChevronLeft, PlusIcon } from "lucide-react";
import { Link } from "react-router-dom";
import { useLocalizedTranslation } from "@/hooks/useTranslation";
import { useWorkspacePath } from "@/hooks/useWorkspacePath";

export interface ParentPage {
  // The parent's name, as the sidebar has it
  title: string;
  // Its address inside the workspace, or an /admin one
  to: string;
}

export function SiteHeader({
  pageName,
  description,
  parent,
  ownHeading = false,
  onCreate,
}: {
  pageName: string;
  // A line under the title
  description?: React.ReactNode;
  // The page this one is reached from, shown as a way back above the title
  parent?: ParentPage;
  // The page draws a heading of its own
  ownHeading?: boolean;
  onCreate?: () => void;
  }) {
  const { t } = useLocalizedTranslation();
  const workspacePath = useWorkspacePath();

  return (
    <header className="mx-auto flex w-full max-w-6xl shrink-0 flex-col gap-4 px-4 pt-5 pb-3 lg:px-8">
      {parent && (
        <div className="flex min-w-0 items-center gap-2 text-sm">
          <SidebarTrigger className="-ml-1.5 shrink-0 text-muted-foreground" />
          <Link
            to={workspacePath(parent.to)}
            className="flex min-w-0 items-center gap-1 text-muted-foreground transition-colors hover:text-foreground"
          >
            <ChevronLeft className="size-4 shrink-0" aria-hidden />
            <span className="truncate">{parent.title}</span>
          </Link>
        </div>
      )}
      {!ownHeading && (
        <div className="flex items-start gap-2">
          {!parent && <SidebarTrigger className="mt-0.5 -ml-1.5 shrink-0 text-muted-foreground" />}
          <div className="min-w-0 flex-1">
            <h1 className="text-xl font-semibold tracking-tight break-words sm:text-2xl">{pageName}</h1>
            {description && <p className="mt-1 text-sm text-muted-foreground">{description}</p>}
          </div>
          {onCreate && (
            <Button onClick={onCreate} data-testid="create-entity">
              <PlusIcon />
              {t("common.create")}
            </Button>
          )}
        </div>
      )}
    </header>
  );
}
