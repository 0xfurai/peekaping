import { intervalsDefaultValues } from "./schema";

// The types whose status the server knows by itself, from the pushes it got or what a person set.
// They run on the local probe alone and need no executor on it. Keep in step with ServerTypes in
// apps/server/internal/modules/shared/monitor_type.go.
export const isServerType = (type: string): boolean => type === "push" || type === "manual";

// The form's values as they are checked and submitted. A manual monitor checks nothing, so its form
// leaves out the retries and the timeout: they get values that are valid beside any interval, since
// an error on a field out of sight couldn't be corrected.
export const withEffectiveIntervals = <
  T extends { type: string; interval: number; retry_interval: number; max_retries: number; timeout: number },
>(
  values: T
): T =>
  values.type === "manual"
    ? { ...values, max_retries: 0, retry_interval: values.interval, timeout: intervalsDefaultValues.timeout }
    : values;
