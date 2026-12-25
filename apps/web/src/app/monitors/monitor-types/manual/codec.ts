import type { MonitorCreateUpdateDto, MonitorMonitorResponseDto } from "@/api";
import type { ManualFormValues } from "./schema";
import { LOCAL_PROBE_ID } from "@/app/probes/components/local-probe";
import { parseMonitorConfig } from "../monitor-target";
import { deserializeMonitorBase, serializeMonitorBase } from "../shared/codec";

export interface ManualConfig {
  status: "up" | "down";
}

export const manualConfig = (status: ManualConfig["status"]): string =>
  JSON.stringify({ status } satisfies ManualConfig);

export const deserialize = (data: MonitorMonitorResponseDto): ManualFormValues => ({
  type: "manual",
  ...deserializeMonitorBase(data),
  manual_status: parseMonitorConfig(data.config).status === "down" ? "down" : "up",
});

export const serialize = (values: ManualFormValues): MonitorCreateUpdateDto => ({
  type: "manual",
  ...serializeMonitorBase(values),
  // The server reports the status itself, so the monitor is on the local probe whichever probes
  // the form holds, and has one location with no rule to choose
  probe_ids: [LOCAL_PROBE_ID],
  location_rule: "any",
  location_threshold: null,
  config: manualConfig(values.manual_status),
});
