import { useEffect, useMemo } from "react";
import { ChevronRight } from "lucide-react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { getMonitorsOptions } from "@/api/@tanstack/react-query.gen";
import type { HeartbeatModel } from "@/api";
import { StatusDot } from "@/components/status-dot";
import { useWorkspaceHeartbeats } from "@/context/websocket-context";
import { useLocalizedTranslation } from "@/hooks/useTranslation";
import { createStatusChanges } from "./groups/status-changes";
import { createThrottle } from "./groups/throttle";

// As many Down monitors as are counted: past it the number reads as "20+"
const MOST_COUNTED = 20;
const REFRESH_INTERVAL_MS = 3000;
const REFRESH_DELAY_MS = 500;

const downQuery = () => getMonitorsOptions({ query: { status: 0, active: true, limit: MOST_COUNTED } });
const upQuery = () => getMonitorsOptions({ query: { status: 1, active: true, limit: 1 } });

// The state of the workspace in a line above its monitors: how many are Down, or that none is.
// It says nothing until a monitor is Up or Down.
const MonitorsOverview = ({ onShowDown }: { onShowDown: () => void }) => {
  const { t } = useLocalizedTranslation();
  const queryClient = useQueryClient();
  const { data: down } = useQuery({ ...downQuery(), refetchOnMount: "always" });
  const { data: up } = useQuery({ ...upQuery(), refetchOnMount: "always" });

  const refresh = useMemo(
    () =>
      createThrottle(
        async () => {
          await Promise.all(
            [downQuery(), upQuery()].map(({ queryKey }) => queryClient.invalidateQueries({ queryKey, exact: true }))
          );
        },
        REFRESH_INTERVAL_MS,
        REFRESH_DELAY_MS
      ),
    [queryClient]
  );
  useEffect(() => refresh.cancel, [refresh]);
  const changed = useMemo(() => createStatusChanges(), []);
  useWorkspaceHeartbeats((heartbeat: HeartbeatModel) => {
    if (changed(heartbeat)) refresh.call();
  });

  if (!down || !up) return null;
  const downCount = down.data?.length ?? 0;
  if (!downCount && !up.data?.length) return null;

  return (
    <div className="flex items-center gap-4 pt-1 pb-6" role="status" data-testid="monitors-overview">
      <StatusDot large className={downCount ? "text-status-down" : "text-status-up"} />
      {downCount ? (
        <button
          type="button"
          className="group/down flex cursor-pointer items-center gap-1.5 rounded-md text-xl font-semibold tracking-tight"
          onClick={onShowDown}
        >
          {t("monitors.overview.down", { number: downCount === MOST_COUNTED ? `${MOST_COUNTED}+` : downCount })}
          <ChevronRight
            className="size-5 text-muted-foreground transition-transform group-hover/down:translate-x-0.5"
            aria-hidden
          />
        </button>
      ) : (
        <p className="text-xl font-semibold tracking-tight">{t("monitors.overview.none_down")}</p>
      )}
    </div>
  );
};

export default MonitorsOverview;
