import type { MonitorCreateUpdateDto, MonitorMonitorResponseDto } from "@/api";
import { LOCAL_PROBE_ID } from "@/app/probes/components/local-probe";
import type { MonitorBaseValues } from "./schema";

// The probes a saved monitor runs on. One with none, such as an older response, is on the local probe.
export const monitorProbeIds = (data: { probe_ids?: string[] | null }): string[] =>
  data.probe_ids?.length ? data.probe_ids : [LOCAL_PROBE_ID];

// The form values of the fields every monitor type has, read from a saved monitor. A field the
// API left out gets the value a new monitor starts with.
export const deserializeMonitorBase = (data: MonitorMonitorResponseDto): MonitorBaseValues => ({
  name: data.name ?? "",
  icon: data.icon ?? "",
  group_id: data.group_id ?? "",
  interval: data.interval ?? 60,
  timeout: data.timeout ?? 16,
  max_retries: data.max_retries ?? 3,
  retry_interval: data.retry_interval ?? 60,
  resend_interval: data.resend_interval ?? 10,
  notification_ids: data.notification_ids ?? [],
  domain_expiry_notification: data.domain_expiry_notification ?? false,
  tag_ids: data.tag_ids ?? [],
  probe_ids: monitorProbeIds(data),
  location_rule: data.location_rule ?? "any",
  location_threshold: data.location_threshold ?? null,
  upside_down: data.upside_down ?? false,
  slow_response_mode: data.slow_response_mode ?? "off",
  slow_response_threshold_ms: data.slow_response_threshold_ms ?? 500,
  slow_response_multiplier: data.slow_response_multiplier ?? 2,
  slow_response_min_ms: data.slow_response_min_ms ?? 100,
  slow_response_consecutive: data.slow_response_consecutive ?? 3,
});

// Slow response alerts are off in upside-down mode, whatever the form holds from before the switch:
// the API refuses the two together
const serializeSlowResponse = (values: MonitorBaseValues) => {
  const mode = values.upside_down ? "off" : values.slow_response_mode;
  return {
    slow_response_mode: mode,
    slow_response_threshold_ms: mode === "fixed" ? values.slow_response_threshold_ms : null,
    slow_response_multiplier: mode === "baseline" ? values.slow_response_multiplier : null,
    slow_response_min_ms: mode === "baseline" ? values.slow_response_min_ms : null,
    slow_response_consecutive: mode === "off" ? 3 : (values.slow_response_consecutive ?? 3),
  };
};

// The request body fields every monitor type sends. The type's codec adds `type` and `config`.
export const serializeMonitorBase = (
  values: MonitorBaseValues
): Pick<
  MonitorCreateUpdateDto,
  | "name"
  | "icon"
  | "group_id"
  | "interval"
  | "timeout"
  | "max_retries"
  | "retry_interval"
  | "resend_interval"
  | "notification_ids"
  | "domain_expiry_notification"
  | "tag_ids"
  | "probe_ids"
  | "location_rule"
  | "location_threshold"
  | "upside_down"
  | "slow_response_mode"
  | "slow_response_threshold_ms"
  | "slow_response_multiplier"
  | "slow_response_min_ms"
  | "slow_response_consecutive"
> => ({
  name: values.name,
  icon: values.icon,
  // No group is no group_id: a new monitor then has none. An edit says what was chosen (group-id.ts).
  group_id: values.group_id || undefined,
  interval: values.interval,
  timeout: values.timeout,
  max_retries: values.max_retries,
  retry_interval: values.retry_interval,
  resend_interval: values.resend_interval,
  notification_ids: values.notification_ids,
  domain_expiry_notification: values.domain_expiry_notification,
  tag_ids: values.tag_ids,
  // None ticked is no probe_ids rather than an empty list: a new monitor then runs on the default
  // probes, and the API refuses an empty list
  probe_ids: values.probe_ids.length ? values.probe_ids : undefined,
  location_rule: values.location_rule,
  // The threshold is only for "at least"; the form keeps one typed before a switch to another rule
  location_threshold: values.location_rule === "at_least" ? values.location_threshold : null,
  upside_down: values.upside_down,
  ...serializeSlowResponse(values),
});
