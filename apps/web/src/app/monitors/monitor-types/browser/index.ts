import { defineMonitorType } from "../definition";
import { browserSchema, browserDefaultValues } from "./schema";
import { deserialize, serialize, formatTarget } from "./codec";
import BrowserForm from "./form";

export const browserMonitorType = defineMonitorType({
  type: "browser",
  labelKey: "monitors.form.type.browser",
  schema: browserSchema,
  defaultValues: browserDefaultValues,
  deserialize,
  serialize,
  formatTarget,
  Form: BrowserForm,
});
