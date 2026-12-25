import { intervalsDefaultValues, type SlowResponseMode } from "./schema";

// The types whose status the server knows by itself, from the pushes it got or what a person set.
// They run on the local probe alone and need no executor on it. Keep in step with ServerTypes in
// apps/server/internal/modules/shared/monitor_type.go.
export const isServerType = (type: string): boolean => type === "push" || type === "manual";

// The form's values as they are checked and submitted. A manual monitor checks nothing, so its form
// leaves out the retries, the timeout, upside-down mode and the slow response alert: they get values
// that are valid beside any interval, since an error on a field out of sight couldn't be corrected.
export const withEffectiveIntervals = <
  T extends {
    type: string;
    interval: number;
    retry_interval: number;
    max_retries: number;
    timeout: number;
    upside_down: boolean;
    slow_response_mode: SlowResponseMode;
  },
>(
  values: T
): T =>
  values.type === "manual"
    ? {
        ...values,
        max_retries: 0,
        retry_interval: values.interval,
        timeout: intervalsDefaultValues.timeout,
        upside_down: false,
        slow_response_mode: "off",
      }
    : values;
