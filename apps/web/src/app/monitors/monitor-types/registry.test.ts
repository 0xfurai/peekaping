import { describe, expect, it } from "vitest";
import type { MonitorMonitorResponseDto } from "@/api";
import { LOCAL_PROBE_ID } from "@/app/probes/components/local-probe";
import {
  monitorTypes,
  monitorFormSchema,
  checkedMonitorFormSchema,
  deserializeMonitor,
  serializeMonitor,
  cloneMonitor,
} from "./registry";
import { withEffectiveProbes } from "./shared/probe-support";
import { isServerType } from "./shared/server-types";

// What the API returns for a monitor saved from the given request body
const savedMonitor = (body: ReturnType<typeof serializeMonitor>): MonitorMonitorResponseDto => ({
  ...body,
  id: "monitor-1",
  icon: body.icon ?? undefined,
  group_id: body.group_id ?? "",
  position: 0,
  config: body.config ?? "{}",
  max_retries: body.max_retries ?? 0,
  resend_interval: body.resend_interval ?? 0,
  location_rule: body.location_rule ?? "any",
  location_threshold: body.location_threshold ?? null,
  domain_expiry_notification: body.domain_expiry_notification ?? false,
  upside_down: body.upside_down ?? false,
  slow_response_mode: body.slow_response_mode ?? "off",
  slow_response_threshold_ms: body.slow_response_threshold_ms ?? null,
  slow_response_multiplier: body.slow_response_multiplier ?? null,
  slow_response_min_ms: body.slow_response_min_ms ?? null,
  slow_response_consecutive: body.slow_response_consecutive ?? 3,
  proxy_id: body.proxy_id ?? "",
  push_token: body.push_token ?? "",
  probe_ids: body.probe_ids ?? ["local"],
  locations: (body.probe_ids ?? ["local"]).map((probe_id) => ({
    probe_id,
    probe_name: probe_id,
    online: true,
    status: null,
    last_ping: null,
    last_heartbeat_at: null,
  })),
  tag_ids: body.tag_ids ?? [],
  type_disabled: false,
  over_limit: false,
  active: true,
  status: 1,
  created_at: "2026-10-22T00:00:00Z",
  updated_at: "2026-10-22T00:00:00Z",
});

describe("monitor type registry", () => {
  it("counts Unicode code points in monitor icons", () => {
    const values = monitorTypes[0].defaultValues;
    expect(monitorFormSchema.safeParse({ ...values, icon: "🌐".repeat(8) }).success).toBe(true);
    expect(monitorFormSchema.safeParse({ ...values, icon: "🌐".repeat(9) }).success).toBe(false);
  });

  it("preserves non-breaking spaces in the icon when only the name changes", () => {
    const icon = "\u00a0🌐\u00a0";
    const saved = savedMonitor({ ...serializeMonitor(monitorTypes[0].defaultValues), icon });
    const loaded = deserializeMonitor(saved);
    const renamed = checkedMonitorFormSchema.parse({ ...loaded, name: "Renamed" });
    expect(serializeMonitor(renamed)).toMatchObject({ name: "Renamed", icon });

    const cleared = checkedMonitorFormSchema.parse({ ...loaded, icon: "" });
    expect(serializeMonitor(cleared).icon).toBe("");
  });

  it("lists each type once, under the type its schema declares", () => {
    const types = monitorTypes.map((definition) => definition.type);
    expect(new Set(types).size).toBe(types.length);
    for (const definition of monitorTypes) {
      expect(definition.schema.shape.type.value).toBe(definition.type);
    }
  });

  describe.each(monitorTypes.map((definition) => [definition.type, definition] as const))(
    "%s",
    (type, definition) => {
      it("is the type the form schema picks for its values", () => {
        const picked = monitorFormSchema.options.find(
          (option) => option.shape.type.value === definition.defaultValues.type
        );
        expect(picked).toBe(definition.schema);
      });

      it("reads back what it writes", () => {
        const body = definition.serialize(definition.defaultValues as never);
        expect(body.type).toBe(type);
        expect(() => JSON.parse(body.config ?? "{}")).not.toThrow();
        expect(deserializeMonitor(savedMonitor(body))).toEqual(definition.defaultValues);
      });

      it("saves and reopens the monitor icon independently of its config", () => {
        // Several forms start with a required field empty or a placeholder address.
        const required: Record<string, object> = {
          "http-keyword": { keyword: "healthy" },
          docker: { container_id: "shop" },
          sqlserver: { database_connection_string: "Server=db;Database=shop;User Id=test;Password=test" },
          redis: { databaseConnectionString: "redis://db:6379" },
          rabbitmq: { username: "test", password: "test" },
        };
        const values = definition.schema.parse({ ...definition.defaultValues, ...required[type], icon: "👩🏽‍💻" });
        const body = serializeMonitor(values);
        expect(body.icon).toBe("👩🏽‍💻");
        expect(deserializeMonitor(savedMonitor(body)).icon).toBe(body.icon);
        expect(cloneMonitor(savedMonitor(body))?.icon).toBe(body.icon);
      });

      it("starts on the local probe", () => {
        expect(definition.defaultValues.probe_ids).toEqual([LOCAL_PROBE_ID]);
      });

      it("reads back the probe it writes", () => {
        // A push or manual monitor runs on the local probe whichever probe the form holds
        const probe = isServerType(type) ? LOCAL_PROBE_ID : "probe-1";
        const body = definition.serialize({ ...definition.defaultValues, probe_ids: ["probe-1"] } as never);
        expect(body.probe_ids).toEqual([probe]);
        expect(deserializeMonitor(savedMonitor(body)).probe_ids).toEqual([probe]);
      });

      it("reads back several probes in the order it writes them", () => {
        // A push or manual monitor runs on the local probe whichever probes the form holds
        const probes = isServerType(type) ? [LOCAL_PROBE_ID] : ["probe-2", LOCAL_PROBE_ID, "probe-1"];
        const body = definition.serialize({
          ...definition.defaultValues,
          probe_ids: ["probe-2", LOCAL_PROBE_ID, "probe-1"],
        } as never);
        expect(body.probe_ids).toEqual(probes);
        expect(deserializeMonitor(savedMonitor(body)).probe_ids).toEqual(probes);
      });

      it("reads back the location rule it writes", () => {
        // A push or manual monitor runs on the local probe alone, so its rule is always any
        const rule = isServerType(type) ? ["any", null] : ["at_least", 2];
        const body = definition.serialize({
          ...definition.defaultValues,
          probe_ids: ["probe-1", "probe-2", "probe-3"],
          location_rule: "at_least",
          location_threshold: 2,
        } as never);
        expect([body.location_rule, body.location_threshold]).toEqual(rule);
        const saved = deserializeMonitor(savedMonitor(body));
        expect([saved.location_rule, saved.location_threshold]).toEqual(rule);
      });

      it("sends no threshold unless the rule is at least", () => {
        // A push or manual monitor is always on the any rule
        for (const location_rule of isServerType(type) ? [] : (["any", "all"] as const)) {
          // The threshold a user typed before switching rules stays in the form
          const body = definition.serialize({ ...definition.defaultValues, location_rule, location_threshold: 3 } as never);
          expect(body.location_rule).toBe(location_rule);
          expect(body.location_threshold).toBeNull();
        }
      });

      it("reads back the domain expiry setting it writes", () => {
        const body = definition.serialize({ ...definition.defaultValues, domain_expiry_notification: true } as never);
        expect(body.domain_expiry_notification).toBe(true);
        expect(deserializeMonitor(savedMonitor(body)).domain_expiry_notification).toBe(true);
        expect(definition.defaultValues.domain_expiry_notification).toBe(false);
      });

      it("reads back upside-down mode, which turns slow response alerts off", () => {
        // The alert settings typed before the switch stay in the form, hidden, even a wrong one
        const values = {
          ...definition.defaultValues,
          upside_down: true,
          slow_response_mode: "fixed",
          slow_response_threshold_ms: 0,
        };
        const body = definition.serialize(values as never);
        expect(body.upside_down).toBe(true);
        expect(body.slow_response_mode).toBe("off");
        expect(body.slow_response_threshold_ms).toBeNull();
        expect(deserializeMonitor(savedMonitor(body)).upside_down).toBe(true);
        const issues = checkedMonitorFormSchema.safeParse(values).error?.issues ?? [];
        expect(issues.filter((issue) => issue.path[0] === "slow_response_threshold_ms")).toEqual([]);
      });

      it("starts on the any rule", () => {
        expect(definition.defaultValues.location_rule).toBe("any");
        expect(definition.defaultValues.location_threshold).toBeNull();
      });

      it("refuses a threshold higher than the probes, or lower than one", () => {
        const values = { ...definition.defaultValues, location_rule: "at_least", probe_ids: ["probe-1", "probe-2"] };
        const thresholdIssues = (location_threshold: unknown) =>
          checkedMonitorFormSchema
            .safeParse({ ...values, location_threshold })
            .error?.issues.filter((issue) => issue.path[0] === "location_threshold") ?? [];
        if (isServerType(type)) {
          // Fixed to the local probe and the any rule, whatever the form holds
          expect(thresholdIssues(3)).toHaveLength(0);
          return;
        }
        expect(thresholdIssues(3)).toHaveLength(1);
        expect(thresholdIssues(0)).toHaveLength(1);
        expect(thresholdIssues(null)).toHaveLength(1);
        expect(thresholdIssues(1)).toHaveLength(0);
        expect(thresholdIssues(2)).toHaveLength(0);
        // The number input hands the form a string
        expect(thresholdIssues("2")).toHaveLength(0);
        expect(thresholdIssues("3")).toHaveLength(1);
      });

      it("doesn't check the threshold of another rule", () => {
        const result = checkedMonitorFormSchema.safeParse({
          ...definition.defaultValues,
          location_rule: "all",
          location_threshold: 9,
        });
        expect(result.error?.issues.filter((issue) => issue.path[0] === "location_threshold") ?? []).toHaveLength(0);
      });

      it("saves a leftover threshold of another rule as no threshold", () => {
        // A user types a bad N under "at least", then switches to a rule with no number input
        const probe_ids = ["probe-1", "probe-2"];
        for (const location_rule of isServerType(type) ? [] : (["any", "all"] as const)) {
          for (const location_threshold of [0, 3, "0", "", null]) {
            const values = { ...definition.defaultValues, probe_ids, location_rule, location_threshold };
            const result = checkedMonitorFormSchema.safeParse(values);
            expect(result.error?.issues.filter((issue) => issue.path[0] === "location_threshold") ?? []).toHaveLength(0);
            expect(serializeMonitor(values as never).location_threshold).toBeNull();
          }
        }
      });

      it("refuses a timeout above 80% of the interval, and takes one up to it", () => {
        const timeoutIssues = (interval: unknown, timeout: unknown) =>
          checkedMonitorFormSchema
            .safeParse({ ...definition.defaultValues, interval, timeout })
            .error?.issues.filter((issue) => issue.path[0] === "timeout") ?? [];
        const tooLong = timeoutIssues(60, 49);
        expect(tooLong).toHaveLength(1);
        expect(tooLong[0].message).toBe("monitors.form.shared.intervals.timeout_too_long");
        expect(timeoutIssues(60, 48)).toHaveLength(0);
        // The shortest interval and the shortest timeout
        expect(timeoutIssues(20, 16)).toHaveLength(0);
        expect(timeoutIssues(20, 17)).toHaveLength(1);
        // The number inputs hand the form strings
        expect(timeoutIssues("60", "49")).toHaveLength(1);
        expect(timeoutIssues("60", "48")).toHaveLength(0);
      });

      it("refuses a monitor on no probe", () => {
        const result = definition.schema.safeParse({ ...definition.defaultValues, probe_ids: [] });
        expect(result.success).toBe(false);
        expect(result.error?.issues.some((issue) => issue.path[0] === "probe_ids")).toBe(true);
      });

      it("serializes through the registry by the values' type", () => {
        expect(serializeMonitor(definition.defaultValues)).toEqual(
          definition.serialize(definition.defaultValues as never)
        );
      });

      it("handles slow response alert modes and clears irrelevant fields", () => {
        const fixedBody = definition.serialize({
          ...definition.defaultValues,
          slow_response_mode: "fixed",
          slow_response_threshold_ms: 450,
          slow_response_multiplier: 2.5,
          slow_response_min_ms: 100,
          slow_response_consecutive: 2,
        } as never);
        expect(fixedBody.slow_response_mode).toBe("fixed");
        expect(fixedBody.slow_response_threshold_ms).toBe(450);
        expect(fixedBody.slow_response_multiplier).toBeNull();
        expect(fixedBody.slow_response_min_ms).toBeNull();
        expect(fixedBody.slow_response_consecutive).toBe(2);

        const baselineBody = definition.serialize({
          ...definition.defaultValues,
          slow_response_mode: "baseline",
          slow_response_threshold_ms: 450,
          slow_response_multiplier: 2.5,
          slow_response_min_ms: 120,
          slow_response_consecutive: 4,
        } as never);
        expect(baselineBody.slow_response_mode).toBe("baseline");
        expect(baselineBody.slow_response_threshold_ms).toBeNull();
        expect(baselineBody.slow_response_multiplier).toBe(2.5);
        expect(baselineBody.slow_response_min_ms).toBe(120);
        expect(baselineBody.slow_response_consecutive).toBe(4);
      });

      it("validates slow response fields according to the chosen mode", () => {
        const parseIssues = (over: Record<string, unknown>, field: string) =>
          checkedMonitorFormSchema
            .safeParse({ ...definition.defaultValues, ...over })
            .error?.issues.filter((issue) => issue.path[0] === field) ?? [];

        expect(
          parseIssues({ slow_response_mode: "fixed", slow_response_threshold_ms: 0 }, "slow_response_threshold_ms")
        ).toHaveLength(1);
        expect(
          parseIssues({ slow_response_mode: "fixed", slow_response_threshold_ms: 250 }, "slow_response_threshold_ms")
        ).toHaveLength(0);
        expect(
          parseIssues({ slow_response_mode: "baseline", slow_response_multiplier: 1 }, "slow_response_multiplier")
        ).toHaveLength(1);
        expect(
          parseIssues({ slow_response_mode: "baseline", slow_response_multiplier: 2.2 }, "slow_response_multiplier")
        ).toHaveLength(0);
        expect(
          parseIssues({ slow_response_mode: "baseline", slow_response_min_ms: -5 }, "slow_response_min_ms")
        ).toHaveLength(1);
      });
    }
  );

  describe.each(["http", "http-keyword", "http-json-query"] as const)("%s max redirects", (type) => {
    const definition = monitorTypes.find((candidate) => candidate.type === type)!;
    const withMaxRedirects = (max_redirects?: number) => {
      const body = definition.serialize(definition.defaultValues as never);
      const config = JSON.parse(body.config ?? "{}");
      delete config.max_redirects;
      if (max_redirects !== undefined) config.max_redirects = max_redirects;
      return savedMonitor({ ...body, config: JSON.stringify(config) });
    };
    const sentMaxRedirects = (monitor: MonitorMonitorResponseDto) =>
      JSON.parse(serializeMonitor(deserializeMonitor(monitor)).config ?? "{}").max_redirects;

    it("keeps a monitor saved with 0 at 0 when it is edited", () => {
      const edited = deserializeMonitor(withMaxRedirects(0));
      expect("max_redirects" in edited && edited.max_redirects).toBe(0);
      expect(sentMaxRedirects(withMaxRedirects(0))).toBe(0);
    });

    it("keeps the number a monitor was saved with when it is edited", () => {
      expect(sentMaxRedirects(withMaxRedirects(25))).toBe(25);
    });

    it("shows 10 for a monitor saved without max redirects", () => {
      expect(sentMaxRedirects(withMaxRedirects())).toBe(10);
    });

    it("takes 0 in the form and refuses a negative number", () => {
      const issues = (max_redirects: unknown) =>
        definition.schema
          .safeParse({ ...definition.defaultValues, max_redirects })
          .error?.issues.filter((issue) => issue.path[0] === "max_redirects") ?? [];
      expect(issues(0)).toHaveLength(0);
      // The number input hands the form a string
      expect(issues("0")).toHaveLength(0);
      expect(issues(-1)).toHaveLength(1);
    });
  });

  it("clones a monitor under a copy's name", () => {
    const [http] = monitorTypes;
    const body = http.serialize(http.defaultValues);
    const clone = cloneMonitor(savedMonitor({ ...body, name: "Site" }));
    expect(clone?.name).toBe("Site Copy");
    expect(clone?.type).toBe("http");
  });

  it("puts a monitor whose response has no probe on the local probe", () => {
    const [http] = monitorTypes;
    const saved = savedMonitor(http.serialize(http.defaultValues));
    // A server from before probes sends no probe_ids at all
    const withoutProbes: Partial<MonitorMonitorResponseDto> = { ...saved };
    delete withoutProbes.probe_ids;
    expect(deserializeMonitor(withoutProbes as MonitorMonitorResponseDto).probe_ids).toEqual([LOCAL_PROBE_ID]);
    expect(deserializeMonitor({ ...saved, probe_ids: [] }).probe_ids).toEqual([LOCAL_PROBE_ID]);
  });

  it.each(["push", "manual"])("keeps a %s monitor on the local probe", (type) => {
    const definition = monitorTypes.find((candidate) => candidate.type === type)!;
    const body = definition.serialize({ ...definition.defaultValues, probe_ids: ["probe-1"] } as never);
    expect(body.probe_ids).toEqual([LOCAL_PROBE_ID]);
  });

  it("takes a push monitor with no probe in the form as one on the local probe", () => {
    const push = monitorTypes.find((definition) => definition.type === "push")!;
    // The field shows Local for a push monitor, whatever the form holds
    const checked = withEffectiveProbes({ ...push.defaultValues, probe_ids: [] });
    const result = monitorFormSchema.safeParse(checked);
    expect(result.error?.issues).toBeUndefined();
    expect(serializeMonitor(result.data!).probe_ids).toEqual([LOCAL_PROBE_ID]);
    // Another type still needs a probe
    const [http] = monitorTypes;
    expect(monitorFormSchema.safeParse(withEffectiveProbes({ ...http.defaultValues, probe_ids: [] })).success).toBe(
      false
    );
  });

  it("takes only a ws or wss URL for a WebSocket monitor", () => {
    const websocket = monitorTypes.find((definition) => definition.type === "websocket")!;
    const accepts = (url: string) => websocket.schema.safeParse({ ...websocket.defaultValues, url }).success;
    expect(accepts("ws://localhost:8080/feed")).toBe(true);
    expect(accepts("wss://example.com")).toBe(true);
    expect(accepts("https://example.com")).toBe(false);
    expect(accepts("example.com")).toBe(false);
    expect(accepts("wss:example.com/feed")).toBe(false);
  });

  it("takes only an object with text values as the headers of a WebSocket monitor", () => {
    const websocket = monitorTypes.find((definition) => definition.type === "websocket")!;
    const accepts = (headers: string) => websocket.schema.safeParse({ ...websocket.defaultValues, headers }).success;
    expect(accepts("")).toBe(true);
    expect(accepts('{"X-Test":"1"}')).toBe(true);
    expect(accepts('{"X-Test":1}')).toBe(false);
    expect(accepts('["X-Test"]')).toBe(false);
    expect(accepts("{")).toBe(false);
  });

  it("reads and writes the status of a manual monitor", () => {
    const manual = monitorTypes.find((definition) => definition.type === "manual")!;
    const body = manual.serialize({ ...manual.defaultValues, manual_status: "down" });
    expect(JSON.parse(body.config!)).toEqual({ status: "down" });
    expect(deserializeMonitor(savedMonitor(body))).toMatchObject({ manual_status: "down" });
  });

  it("refuses a monitor of an unknown type", () => {
    expect(() => deserializeMonitor({ id: "x", type: "carrier-pigeon" } as MonitorMonitorResponseDto)).toThrow(
      /carrier-pigeon/
    );
  });
});
