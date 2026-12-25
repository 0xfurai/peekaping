import { defineMonitorType } from "../definition";
import { manualSchema, manualDefaultValues } from "./schema";
import { deserialize, serialize } from "./codec";
import ManualForm from "./form";

export const manualMonitorType = defineMonitorType({
  type: "manual",
  labelKey: "monitors.form.type.manual",
  schema: manualSchema,
  defaultValues: manualDefaultValues,
  deserialize,
  serialize,
  Form: ManualForm,
});
