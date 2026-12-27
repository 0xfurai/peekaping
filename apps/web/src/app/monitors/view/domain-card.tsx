import type { DomainExpiryInfo } from "@/api";
import { getMonitorsByIdDomainExpiryOptions } from "@/api/@tanstack/react-query.gen";
import { Card } from "@/components/ui/card";
import { useLocalizedTranslation } from "@/hooks/useTranslation";
import { cn } from "@/lib/utils";
import { useQuery } from "@tanstack/react-query";
import dayjs from "dayjs";
import { AlertTriangle, Globe, Loader2 } from "lucide-react";

const daysColor = (days: number) => {
  if (days <= 7) return "text-status-down";
  if (days <= 30) return "text-status-pending";
  return "text-status-up";
};

const ExpiryDate = ({ expiresAt, days }: { expiresAt: string; days: number }) => {
  const { t } = useLocalizedTranslation();
  return (
    <>
      <div className={cn("font-semibold text-lg", daysColor(days))}>
        {days > 0 ? `${days} ${t("common.days")}` : t("monitors.view.domain.expired")}
      </div>
      <div className="text-xs text-muted-foreground">
        {days > 0 && t("common.expires")} {dayjs(expiresAt).format("MMM D, YYYY")}
      </div>
      {days > 0 && days <= 30 && (
        <div className="flex items-center gap-1 text-xs text-status-pending">
          <AlertTriangle className="w-3 h-3" />
          {t("monitors.view.expiring_soon")}
        </div>
      )}
    </>
  );
};

const DomainInfo = ({ info, running }: { info: DomainExpiryInfo; running: boolean }) => {
  const { t } = useLocalizedTranslation();
  return (
    <div className="space-y-1">
      {info.domain && <div className="text-sm break-all">{info.domain}</div>}
      {info.expires_at && info.days_remaining !== null && (
        <ExpiryDate expiresAt={info.expires_at} days={info.days_remaining} />
      )}
      {/* Why there is no date, or why the one shown is from an earlier lookup */}
      {info.reason && <div className="text-xs text-muted-foreground">{t(`monitors.view.domain.${info.reason}`)}</div>}
      {info.reason === "lookup_failed" && running && (
        <div className="text-xs text-muted-foreground">{t("monitors.view.domain.lookup_retry")}</div>
      )}
    </div>
  );
};

// When the domain of the monitor's target expires. A monitor that was just given the setting is
// looked up within a minute or so, and one that doesn't run is not.
const DomainCard = ({ monitorId, running }: { monitorId: string; running: boolean }) => {
  const { t } = useLocalizedTranslation();
  const { data, isError } = useQuery({
    ...getMonitorsByIdDomainExpiryOptions({ path: { id: monitorId } }),
    refetchInterval: (query) => running && (query.state.data?.data === null ? 5 * 1000 : 60 * 1000),
  });
  const waiting = !isError && (data === undefined || (running && !data.data));

  return (
    <Card className="gap-1 px-5 py-4" data-testid="domain-card">
      <div className="flex items-center gap-2 text-sm text-muted-foreground">
        <Globe className="w-4 h-4" />
        {t("monitors.view.domain.title")}
      </div>
      {data?.data && <DomainInfo info={data.data} running={running} />}
      {waiting && (
        <div className="flex items-center gap-2 text-sm text-muted-foreground">
          <Loader2 className="w-4 h-4 animate-spin" />
          {t("monitors.view.domain.checking")}
        </div>
      )}
      {!waiting && !data?.data && <div className="text-sm text-muted-foreground">{t("common.unknown")}</div>}
    </Card>
  );
};

export default DomainCard;
