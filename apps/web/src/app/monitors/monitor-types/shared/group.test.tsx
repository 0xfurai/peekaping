import { describe, expect, it, vi } from "vitest";
import { getMonitorGroupsQueryKey } from "@/api/@tanstack/react-query.gen";
import type { MonitorGroupModel, MonitorMonitorResponseDto } from "@/api/types.gen";
import { renderAs, text } from "@/test-support/render-with-me";
import { Form } from "@/components/ui/form";
import { MonitorFormProvider, useMonitorFormContext } from "../../context/monitor-form-context";
import { cloneMonitor, deserializeMonitor, monitorTypes, serializeMonitor, type MonitorFormValues } from "../registry";
import GroupField from "./group";
import { chosenGroupId } from "./group-id";
import { valuesForNewType } from "./type-change";

vi.mock("@/lib/config", () => ({ getConfig: () => ({ API_URL: "" }) }));

const saved = (group_id: string) =>
  ({ id: "m1", name: "Site", type: "http", group_id, config: "{}" }) as MonitorMonitorResponseDto;
const defaults = monitorTypes[0].defaultValues as MonitorFormValues;

describe("a monitor's group in the form", () => {
  it("is read from the saved monitor, and sent", () => {
    const values = deserializeMonitor(saved("g1"));

    expect(values.group_id).toBe("g1");
    expect(serializeMonitor(values).group_id).toBe("g1");
  });

  it("is not sent for a monitor without one", () => {
    expect(serializeMonitor(deserializeMonitor(saved(""))).group_id).toBeUndefined();
    expect(serializeMonitor(defaults).group_id).toBeUndefined();
  });

  it("is kept by a clone", () => {
    expect(serializeMonitor(cloneMonitor(saved("g1"))!).group_id).toBe("g1");
  });

  it("is kept when a new monitor changes type", () => {
    expect(valuesForNewType(defaults, { ...defaults, group_id: "g1" }).group_id).toBe("g1");
  });

  it("is sent by an edit only when another was chosen, empty for none", () => {
    expect(chosenGroupId("g1", "g1")).toBeUndefined();
    expect(chosenGroupId("", "")).toBeUndefined();
    expect(chosenGroupId("g2", "g1")).toBe("g2");
    expect(chosenGroupId("", "g1")).toBe("");
  });

  // The field as the form holds it
  const InForm = () => (
    <Form {...useMonitorFormContext().form}>
      <GroupField />
    </Form>
  );

  const field = (groups: Partial<MonitorGroupModel>[]) =>
    renderAs(
      { instanceAdmin: false, role: "member" },
      <MonitorFormProvider mode="create">
        <InForm />
      </MonitorFormProvider>,
      undefined,
      (queryClient) => queryClient.setQueryData(getMonitorGroupsQueryKey(), { data: groups })
    );

  it("is offered when the workspace has groups", () => {
    expect(field([{ id: "g1", name: "Europe", parent_id: "" }])).toContain(`>${text("monitor_groups.group")}<`);
  });

  it("is hidden when the workspace has no group", () => {
    expect(field([])).toBe("");
  });
});
