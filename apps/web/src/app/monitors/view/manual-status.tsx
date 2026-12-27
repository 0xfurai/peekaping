import { useMutation, useQueryClient } from "@tanstack/react-query";
import type { MonitorMonitorResponseDto, UtilsApiResponseMonitorMonitorResponseDto } from "@/api";
import { getMonitorsByIdQueryKey, patchMonitorsByIdMutation } from "@/api/@tanstack/react-query.gen";
import { Button } from "@/components/ui/button";
import { useLocalizedTranslation } from "@/hooks/useTranslation";
import { commonMutationErrorHandler } from "@/lib/utils";
import { manualConfig } from "../monitor-types/manual/codec";
import { parseMonitorConfig } from "../monitor-types/monitor-target";

// The buttons that set the status of a manual monitor. The one pressed is the status that is set;
// the heartbeat that records it arrives like any other.
const ManualStatus = ({ monitor }: { monitor: MonitorMonitorResponseDto }) => {
  const { t } = useLocalizedTranslation();
  const queryClient = useQueryClient();
  const current = parseMonitorConfig(monitor.config).status;

  const mutation = useMutation({
    ...patchMonitorsByIdMutation(),
    onSuccess: async (response) => {
      const queryKey = getMonitorsByIdQueryKey({ path: { id: monitor.id } });
      // A read that started before the change would put the old status back
      await queryClient.cancelQueries({ queryKey });
      queryClient.setQueryData(
        queryKey,
        (old: UtilsApiResponseMonitorMonitorResponseDto | undefined) =>
          old && { ...old, data: { ...old.data, config: response.data.config } }
      );
      // Someone else may have changed the monitor since
      void queryClient.invalidateQueries({ queryKey });
    },
    onError: commonMutationErrorHandler("Failed to set the status"),
  });

  const options = [
    { status: "up", label: t("monitors.view.status.up") },
    { status: "down", label: t("monitors.view.status.down") },
  ] as const;

  return (
    <div
      className="mb-4 flex items-center gap-2"
      role="group"
      aria-labelledby="manual-status-label"
      data-testid="manual-status"
    >
      <span id="manual-status-label" className="text-sm text-muted-foreground">
        {t("monitors.view.set_status")}
      </span>
      {options.map(({ status, label }) => (
        <Button
          key={status}
          size="sm"
          variant={current === status ? "default" : "outline"}
          aria-pressed={current === status}
          disabled={mutation.isPending || monitor.type_disabled}
          // Sent even when it is the status shown, since someone else may have changed it meanwhile
          onClick={() => mutation.mutate({ path: { id: monitor.id }, body: { config: manualConfig(status) } })}
        >
          {label}
        </Button>
      ))}
    </div>
  );
};

export default ManualStatus;
