import { SidebarTrigger } from "@/components/ui/sidebar";
import { Button } from "./ui/button";
import { PlusIcon } from "lucide-react";
import { useLocalizedTranslation } from "@/hooks/useTranslation";

export function SiteHeader({
  pageName,
  onCreate,
}: {
  pageName: string;
  onCreate?: () => void;
  }) {
  const { t } = useLocalizedTranslation();

  return (
    <header className="mx-auto flex w-full max-w-6xl shrink-0 items-center gap-2 px-4 pt-5 pb-3 lg:px-8">
      <div className="flex min-w-0 flex-1 items-center gap-2">
        <SidebarTrigger className="-ml-1.5 text-muted-foreground" />
        <h1 className="truncate text-xl font-semibold tracking-tight">{pageName}</h1>
      </div>
      {onCreate && (
        <div>
          <Button size="sm" onClick={onCreate} data-testid="create-entity">
            <PlusIcon />
            {t("common.create")}
          </Button>
        </div>
      )}
    </header>
  );
}
