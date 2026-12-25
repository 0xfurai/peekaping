import { useInfiniteQuery } from "@tanstack/react-query";
import { getMonitorsByIdHeartbeatsInfiniteOptions } from "@/api/@tanstack/react-query.gen";
import { useRef, useEffect } from "react";
import { Badge } from "@/components/ui/badge";
import { Card, CardContent } from "@/components/ui/card";
import { Label } from "@/components/ui/label";
import { Switch } from "@/components/ui/switch";
import { TypographyH4 } from "@/components/ui/typography";
import { formatDateToTimezone } from "../../../lib/formatDateToTimezone";
import { useTimezone } from "../../../context/timezone-context";
import { cn } from "@/lib/utils";
import { useLocalizedTranslation } from "@/hooks/useTranslation";
import { instanceLabel } from "../locations";

type ImportantNotificationsListProps = {
  monitorId: string;
  // Lists every heartbeat, not only the important ones
  showAll: boolean;
  onShowAllChange: (showAll: boolean) => void;
  // The hostname of every probe instance on record, by id. A heartbeat names its instance by the
  // hostname here, else by the first 8 characters of the id.
  instanceHostnames?: ReadonlyMap<string, string>;
};

const ImportantNotificationsList = ({ monitorId, showAll, onShowAllChange, instanceHostnames }: ImportantNotificationsListProps) => {
  const { t } = useLocalizedTranslation();
  const sentinelRef = useRef<HTMLDivElement | null>(null);
  const { timezone } = useTimezone();
  const { data, fetchNextPage, hasNextPage, isFetchingNextPage, isLoading } =
    useInfiniteQuery({
      ...getMonitorsByIdHeartbeatsInfiniteOptions({
        path: { id: monitorId },
        query: showAll ? { limit: 20 } : { important: true, limit: 20 },
      }),
      getNextPageParam: (lastPage, pages) => {
        if ((lastPage.data?.length ?? 0) < 20) return undefined;
        return pages.length;
      },
      initialPageParam: 0,
      enabled: !!monitorId,
      staleTime: 0,
    });

  useEffect(() => {
    const node = sentinelRef.current;
    if (!node) return;
    const observer = new window.IntersectionObserver(
      (entries) => {
        const [entry] = entries;
        if (entry.isIntersecting && hasNextPage && !isFetchingNextPage) {
          fetchNextPage();
        }
      },
      { root: null, rootMargin: "0px", threshold: 1.0 }
    );
    observer.observe(node);
    return () => observer.unobserve(node);
  }, [fetchNextPage, hasNextPage, isFetchingNextPage]);

  // A check that ran between two page loads shifts the pages, so a heartbeat can be in both
  const loaded = data?.pages.flatMap((page) => page.data || []) ?? [];
  const heartbeats = [...new Map(loaded.map((hb) => [hb.id, hb])).values()];

  return (
    <div className="mb-6 mt-6">
      <div className="mb-2 flex items-center justify-between gap-4">
        <TypographyH4>
          {showAll ? t("notifications.all_checks") : t("notifications.important")}
        </TypographyH4>
        <div className="flex items-center gap-2">
          <Switch id="show-all-checks" checked={showAll} onCheckedChange={onShowAllChange} />
          <Label htmlFor="show-all-checks">{t("notifications.all_checks")}</Label>
        </div>
      </div>
      {heartbeats.length === 0 && isLoading && (
        <div>{t("common.loading")}</div>
      )}
      {heartbeats.length === 0 && !isLoading && (
        <div className="text-muted-foreground">
          {showAll ? t("common.no_data") : t("notifications.no_important")}
        </div>
      )}

      {heartbeats.map((hb) => (
        <Card key={hb.id} className="mb-2 p-4">
          <CardContent className="p-0 flex flex-col gap-2">
            <div className="flex items-center gap-2">
              <Badge
                className={cn("text-white", {
                  "bg-green-500 border-green-600": hb.status === 1,
                  "bg-red-500 border-red-600":
                    hb.status === 0 || hb.status === 2,
                  "bg-blue-500 border-blue-600": hb.status === 3,
                })}
              >
                {hb.status === 1 && t("common.up")}
                {hb.status === 0 && t("common.down")}
                {hb.status === 2 && t("monitors.view.status.pending")}
                {hb.status === 3 && t("common.maintenance")}
              </Badge>
              <span className="text-xs text-muted-foreground">
                {hb.time && formatDateToTimezone(hb.time, timezone)}
              </span>
            </div>
            {instanceLabel(hb.instance_id, instanceHostnames) && (
              <div className="text-xs text-muted-foreground" data-testid="important-heartbeat-instance">
                {t("bars.instance")}: {instanceLabel(hb.instance_id, instanceHostnames)}
              </div>
            )}
            <div className="font-medium text-sm">{hb.msg}</div>
          </CardContent>
        </Card>
      ))}
      <div ref={sentinelRef} style={{ height: 1 }} />
      {isFetchingNextPage && <div>{t("monitors.card.loading_more")}</div>}
    </div>
  );
};

export default ImportantNotificationsList;
