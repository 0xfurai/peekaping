import { useMemo } from "react";
import type { MaintenanceModel } from "@/api/types.gen";
import { Button } from "@/components/ui/button";
import { ListRow } from "@/components/list-panel";
import { cn } from "@/lib/utils";
import { Trash, Clock, Calendar, Pause, Play, Wrench } from "lucide-react";
import { useLocalizedTranslation } from "@/hooks/useTranslation";

const MaintenanceCard = ({
  maintenance,
  onClick,
  onDelete,
  onToggleActive,
  isPending,
}: {
  maintenance: MaintenanceModel;
  onClick: () => void;
  onDelete: () => void;
  onToggleActive: () => void;
  isPending: boolean;
}) => {
  const { t } = useLocalizedTranslation();
  const handleDeleteClick = (e: React.MouseEvent) => {
    e.stopPropagation(); // Prevent card click when clicking delete button
    onDelete();
  };

  const handleToggleActive = (e: React.MouseEvent) => {
    e.stopPropagation(); // Prevent card click when clicking toggle button
    onToggleActive();
  };

  const getStrategyLabel = (strategy: string) => {
    switch (strategy) {
      case "manual":
        return t("maintenance.strategy.manual");
      case "single":
        return t("maintenance.strategy.single");
      case "cron":
        return t("maintenance.strategy.cron");
      case "recurring-interval":
        return t("maintenance.strategy.recurring_interval");
      case "recurring-weekday":
        return t("maintenance.strategy.recurring_weekday");
      case "recurring-day-of-month":
        return t("maintenance.strategy.recurring_day_of_month");
      default:
        return strategy;
    }
  };

  const formatDate = (dateString?: string) => {
    if (!dateString) return null;
    return new Date(dateString).toLocaleString();
  };

  // Check if maintenance has ended based on end_date_time
  const isMaintenanceEnded = useMemo(() => {
    if (!maintenance.end_date_time) return false;
    const endDate = new Date(maintenance.end_date_time);
    const currentDate = new Date();
    return currentDate > endDate;
  }, [maintenance.end_date_time]);

  // Determine status text
  const statusText = useMemo(() => {
    if (isMaintenanceEnded) return t("maintenance.card.status.ended");
    if (maintenance.active) return t("maintenance.card.status.active");
    return t("maintenance.card.status.inactive");
  }, [isMaintenanceEnded, maintenance.active, t]);

  return (
    <ListRow
      icon={Wrench}
      title={maintenance.title}
      dimmed={isMaintenanceEnded}
      badges={
        <span
          className={cn(
            "flex items-center gap-1.5 text-xs font-medium",
            maintenance.active && !isMaintenanceEnded ? "text-status-maintenance" : "text-muted-foreground"
          )}
        >
          <span className="size-1.5 rounded-full bg-current" aria-hidden />
          {statusText}
        </span>
      }
      meta={
        <>
          {maintenance.description && <p className="mb-1 line-clamp-2">{maintenance.description}</p>}
          <div className="flex flex-wrap items-center gap-x-4 gap-y-1">
            <span>{getStrategyLabel(maintenance.strategy || "")}</span>
            {maintenance.start_date_time && (
              <span className="flex items-center gap-1">
                <Calendar className="size-3" aria-hidden />
                {t("maintenance.card.labels.start", { date: formatDate(maintenance.start_date_time) })}
              </span>
            )}
            {maintenance.end_date_time && (
              <span className="flex items-center gap-1">
                <Calendar className="size-3" aria-hidden />
                {t("maintenance.card.labels.end", { date: formatDate(maintenance.end_date_time) })}
              </span>
            )}
            {maintenance.duration && (
              <span className="flex items-center gap-1">
                <Clock className="size-3" aria-hidden />
                {t("maintenance.card.labels.duration", { duration: maintenance.duration })}
              </span>
            )}
          </div>
        </>
      }
      onClick={onClick}
      actions={
        <>
          <Button
            variant="ghost"
            size="icon"
            onClick={handleToggleActive}
            aria-label={maintenance.active ? t("maintenance.card.aria.pause") : t("maintenance.card.aria.resume")}
            disabled={isPending}
          >
            {maintenance.active ? <Pause /> : <Play />}
          </Button>
          <Button
            variant="ghost"
            size="icon"
            onClick={handleDeleteClick}
            className="hover:text-destructive"
            aria-label={t("maintenance.card.aria.delete", { title: maintenance.title })}
          >
            <Trash />
          </Button>
        </>
      }
    />
  );
};

export default MaintenanceCard;
