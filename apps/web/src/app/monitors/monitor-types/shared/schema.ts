import { z } from "zod";
import { LOCAL_PROBE_ID } from "@/app/probes/components/local-probe";

export const generalDefaultValues = {
  name: "My monitor",
  icon: "",
};

export const generalSchema = z.object({
  name: z.string(),
  // The API counts Unicode code points. A single emoji can take several.
  icon: z.string().trim().refine(
    (icon) => [...icon].length <= 8 && !icon.includes("\0") && !/[\r\n]/.test(icon),
    "forms.validation.monitor_icon"
  ),
});

// A check has to end before the next one is due, so the timeout is at most 80% of the interval.
// The message is an i18n key, which FormMessage translates. The limit is checked in
// timeoutError, since it needs the interval beside the timeout.
export const TIMEOUT_TOO_LONG = "monitors.form.shared.intervals.timeout_too_long";

// The message for an interval or retry interval below the install's MIN_CHECK_INTERVAL. The schema
// keeps 20, the smallest any install allows; the install's own minimum comes from /me, so
// intervalMinimumErrors checks it, and FormMessage fills in the number ({{minimum}}).
export const INTERVAL_TOO_SHORT = "monitors.form.shared.intervals.interval_too_short";

export const intervalsSchema = z.object({
  interval: z.coerce.number().min(20),
  max_retries: z.coerce.number().min(0),
  retry_interval: z.coerce.number().min(20),
  timeout: z.coerce.number().min(16),
  resend_interval: z.coerce.number().min(0),
});

export type IntervalsFormValues = z.infer<typeof intervalsSchema>;

export const intervalsDefaultValues: IntervalsFormValues = {
  interval: 20,
  max_retries: 0,
  retry_interval: 20,
  timeout: 16,
  resend_interval: 0,
};

export const notificationsSchema = z.object({
  notification_ids: z.array(z.string()),
});

export const notificationsDefaultValues = {
  notification_ids: [],
};

export const proxiesSchema = z.object({
  proxy_id: z.string().optional(),
});

// No proxy is the empty string: that is what a saved monitor without one has, and what removing
// a proxy sets
export const proxiesDefaultValues = {
  proxy_id: "",
};

export const tagsDefaultValues = {
  tag_ids: [] as string[],
};

export const tagsSchema = z.object({
  tag_ids: z.array(z.string()),
});

// A monitor runs on one or more probes. The message is an i18n key, which FormMessage translates.
export const probeSchema = z.object({
  probe_ids: z.array(z.string()).min(1, "monitors.form.shared.probe.required"),
});

export const probeDefaultValues = {
  probe_ids: [LOCAL_PROBE_ID],
};

export const LOCATION_RULES = ["any", "all", "at_least"] as const;

export type LocationRule = (typeof LOCATION_RULES)[number];

// How many of the monitor's locations must be Down for it to be Down. The threshold is the N of
// "at least N"; it is null for the other rules. The number input hands the form a string, and an
// emptied one an empty string. The field takes any number, since a value typed under "at least"
// stays in the form after the user switches rule: only that rule checks it, in
// locationThresholdError. The messages are i18n keys, which FormMessage translates.
export const LOCATION_THRESHOLD_INVALID = "monitors.form.shared.location_rule.threshold_invalid";
export const LOCATION_THRESHOLD_TOO_HIGH = "monitors.form.shared.location_rule.threshold_too_high";

export const locationRuleSchema = z.object({
  location_rule: z.enum(LOCATION_RULES),
  // Typed as the number the form holds, as for the coerced fields (the input hands it a string),
  // so that the key stays required in the form's input type
  location_threshold: z.preprocess((value) => {
    if (value === "" || value === null || value === undefined) return null;
    const number = Number(value);
    return Number.isNaN(number) ? null : number;
  }, z.number().nullable()) as z.ZodType<number | null>,
});

export const locationRuleDefaultValues = {
  location_rule: "any" as LocationRule,
  location_threshold: null as number | null,
};

export const domainExpirySchema = z.object({
  domain_expiry_notification: z.boolean(),
});

export const domainExpiryDefaultValues = {
  domain_expiry_notification: false,
};

// The monitor group the monitor is in, "" for none
export const groupSchema = z.object({
  group_id: z.string().optional(),
});

export const groupDefaultValues = {
  group_id: "",
};

export const SLOW_RESPONSE_MODES = ["off", "fixed", "baseline"] as const;

export type SlowResponseMode = (typeof SLOW_RESPONSE_MODES)[number];

const nullableNumber = z.preprocess((value) => {
  if (value === "" || value === null || value === undefined) return null;
  const number = Number(value);
  return Number.isNaN(number) ? null : number;
}, z.number().nullable()) as z.ZodType<number | null>;

export const slowResponseSchema = z.object({
  slow_response_mode: z.enum(SLOW_RESPONSE_MODES),
  slow_response_threshold_ms: nullableNumber,
  slow_response_multiplier: nullableNumber,
  slow_response_min_ms: nullableNumber,
  slow_response_consecutive: nullableNumber,
});

export const slowResponseDefaultValues = {
  slow_response_mode: "off" as SlowResponseMode,
  slow_response_threshold_ms: 500 as number | null,
  slow_response_multiplier: 2 as number | null,
  slow_response_min_ms: 100 as number | null,
  slow_response_consecutive: 3 as number | null,
};

// Whether the monitor turns its results around: a failed check is Up, and one that passes is Down
export const upsideDownSchema = z.object({
  upside_down: z.boolean(),
});

export const upsideDownDefaultValues = {
  upside_down: false,
};

// The fields every monitor type has: the general, group, intervals, notifications, domain expiry,
// tags, probe, location rule, upside-down and slow response sections. A type's schema merges this
// and adds its own fields; proxies are added by the types that use one.
export const monitorBaseSchema = generalSchema
  .merge(groupSchema)
  .merge(intervalsSchema)
  .merge(notificationsSchema)
  .merge(domainExpirySchema)
  .merge(tagsSchema)
  .merge(probeSchema)
  .merge(locationRuleSchema)
  .merge(upsideDownSchema)
  .merge(slowResponseSchema);

export type MonitorBaseValues = z.infer<typeof monitorBaseSchema>;

export const monitorBaseDefaultValues: MonitorBaseValues = {
  ...generalDefaultValues,
  ...groupDefaultValues,
  ...intervalsDefaultValues,
  ...notificationsDefaultValues,
  ...domainExpiryDefaultValues,
  ...tagsDefaultValues,
  ...probeDefaultValues,
  ...locationRuleDefaultValues,
  ...upsideDownDefaultValues,
  ...slowResponseDefaultValues,
};
