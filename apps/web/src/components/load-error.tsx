import { Button } from "@/components/ui/button";
import { useLocalizedTranslation } from "@/hooks/useTranslation";

// What stands in the place of a page whose data couldn't be read
export const LoadError = ({ onRetry }: { onRetry: () => void }) => {
  const { t } = useLocalizedTranslation();
  return (
    <div role="alert" className="flex items-center gap-2 text-sm text-destructive">
      <span>{t("auth.errors.generic")}</span>
      <Button type="button" variant="outline" size="sm" onClick={onRetry}>
        {t("common.retry")}
      </Button>
    </div>
  );
};
