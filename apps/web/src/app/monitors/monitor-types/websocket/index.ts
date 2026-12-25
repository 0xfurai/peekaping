import { defineMonitorType } from "../definition";
import { websocketSchema, websocketDefaultValues } from "./schema";
import { deserialize, serialize, formatTarget } from "./codec";
import WebsocketForm from "./form";

export const websocketMonitorType = defineMonitorType({
  type: "websocket",
  labelKey: "monitors.form.type.websocket",
  schema: websocketSchema,
  defaultValues: websocketDefaultValues,
  deserialize,
  serialize,
  formatTarget,
  Form: WebsocketForm,
});
